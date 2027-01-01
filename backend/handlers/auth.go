package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"pocketsecret/config"
	"pocketsecret/middleware"
	"pocketsecret/models"
	"pocketsecret/repository"
	"pocketsecret/security"
)

var emailRegex = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)

type AuthHandler struct {
	users        *repository.UserRepository
	tokens       *security.TokenManager
	cfg          config.Config
	limiter      *middleware.RateLimiter
	promoLimiter *middleware.RateLimiter
	smartTasks   *repository.SmartTaskRepository
	completions  *repository.CalendarCompletionRepository

	google        *GoogleOAuthHandler
	deleteLimiter *middleware.RateLimiter // при удалении спрашивается пароль: без предела его можно было бы подбирать
}

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type registerPayload struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
	Timezone    string `json:"timezone"` // таймзона устройства: без неё «завтра в 10» попадёт не в те часы
}

func NewAuthHandler(users *repository.UserRepository, tokens *security.TokenManager, cfg config.Config, smartTasks *repository.SmartTaskRepository, completions *repository.CalendarCompletionRepository, google *GoogleOAuthHandler) *AuthHandler {
	return &AuthHandler{
		users:        users,
		tokens:       tokens,
		cfg:          cfg,
		limiter:      middleware.NewRateLimiter(12, time.Minute),
		promoLimiter: middleware.NewRateLimiter(10, time.Minute),
		smartTasks:   smartTasks,
		completions:  completions,

		google:        google,
		deleteLimiter: middleware.NewRateLimiter(10, time.Minute),
	}
}

func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.limiter.Allow(clientIP(r)) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var creds registerPayload
	if err := json.NewDecoder(r.Body).Decode(&creds); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	if err := validateCredentials(creds.Email, creds.Password); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := validateDisplayName(creds.DisplayName); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	hash, err := security.HashPassword(creds.Password)
	if err != nil {
		http.Error(w, "failed to hash password", http.StatusInternalServerError)
		return
	}
	_, tz := zone(creds.Timezone, nil)
	user, err := h.users.Create(r.Context(), creds.Email, hash, strings.TrimSpace(creds.DisplayName), tz)
	if err != nil {
		if err == repository.ErrUserExists {
			http.Error(w, "email already exists", http.StatusConflict)
			return
		}
		http.Error(w, "failed to create user", http.StatusInternalServerError)
		return
	}

	h.respondWithSession(w, r, user)
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.limiter.Allow(clientIP(r)) {
		http.Error(w, "too many requests", http.StatusTooManyRequests)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	var creds credentials
	if err := json.NewDecoder(r.Body).Decode(&creds); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}
	if err := validateCredentials(creds.Email, creds.Password); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	user, err := h.users.FindByEmail(r.Context(), creds.Email)
	if err != nil {
		http.Error(w, "failed to fetch user", http.StatusInternalServerError)
		return
	}
	if user == nil || !security.CheckPassword(user.PasswordHash, creds.Password) {
		http.Error(w, "invalid credentials", http.StatusUnauthorized)
		return
	}

	_ = h.users.TouchLogin(r.Context(), user.ID)
	h.respondWithSession(w, r, user)
}

func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	cookie, err := r.Cookie("refresh_token")
	if err != nil || cookie.Value == "" {
		http.Error(w, "missing refresh token", http.StatusUnauthorized)
		return
	}
	claims, err := h.tokens.ParseRefreshToken(cookie.Value)
	if err != nil {
		http.Error(w, "invalid refresh token", http.StatusUnauthorized)
		return
	}

	user, err := h.users.FindByID(r.Context(), claims.UserID)
	if err != nil {
		http.Error(w, "failed to fetch user", http.StatusInternalServerError)
		return
	}
	if user == nil {
		http.Error(w, "user not found", http.StatusUnauthorized)
		return
	}
	if !claims.IssuedSince(user.SessionsValidAfter) {
		http.Error(w, "session is revoked", http.StatusUnauthorized)
		return
	}

	h.respondWithSession(w, r, user)
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	clearSessionCookie(w, h.cfg)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *AuthHandler) respondWithSession(w http.ResponseWriter, r *http.Request, user *models.User) {
	accessToken, _, err := h.tokens.IssueAccessToken(user.ID)
	if err != nil {
		http.Error(w, "failed to issue access token", http.StatusInternalServerError)
		return
	}
	if err := setSessionCookie(w, h.cfg, h.tokens, user.ID); err != nil {
		http.Error(w, "failed to issue refresh token", http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"access_token": accessToken,
		"user":         h.userJSONForResponse(r.Context(), user.ID, user),
	})
}

// setSessionCookie начинает сессию в этом браузере.
func setSessionCookie(w http.ResponseWriter, cfg config.Config, tokens *security.TokenManager, userID int64) error {
	token, expires, err := tokens.IssueRefreshToken(userID)
	if err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		Expires:  expires,
	})
	return nil
}

func clearSessionCookie(w http.ResponseWriter, cfg config.Config) {
	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Path:     "/",
		HttpOnly: true,
		Secure:   cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (h *AuthHandler) userJSONForResponse(ctx context.Context, userID int64, user *models.User) map[string]interface{} {
	u := publicUserJSON(user)
	if h.smartTasks != nil {
		day, _ := repository.ParseQuotaDay(repository.QuotaDayUTC())
		used, err := h.smartTasks.CountForDay(ctx, userID, day)
		if err == nil {
			u["smart_tasks_today"] = newQuotaState(used, aiLimit(h.cfg, user.Plan))
		}
	}
	return u
}

func validateCredentials(email, password string) error {
	email = strings.TrimSpace(strings.ToLower(email))
	// @telegram.local — служебные адреса пользователей бота, войти или зарегистрироваться с ними нельзя.
	if !emailRegex.MatchString(email) || strings.HasSuffix(email, "@telegram.local") {
		return &validationError{msg: "invalid email"}
	}
	if len(password) < 8 {
		return &validationError{msg: "password must contain at least 8 characters"}
	}
	return nil
}

func validateDisplayName(s string) error {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	if n < 2 {
		return &validationError{msg: "display name must be at least 2 characters"}
	}
	if n > 80 {
		return &validationError{msg: "display name must be at most 80 characters"}
	}
	return nil
}

type validationError struct {
	msg string
}

func (e *validationError) Error() string {
	return e.msg
}

func clientIP(r *http.Request) string {
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		parts := strings.Split(forwarded, ",")
		// Берём самый правый IP — он добавлен доверенным прокси (nginx),
		// а не самим клиентом, который может записать в начало любое значение.
		return strings.TrimSpace(parts[len(parts)-1])
	}
	return r.RemoteAddr
}
