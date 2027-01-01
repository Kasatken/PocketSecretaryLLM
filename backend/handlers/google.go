package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"

	"pocketsecret/config"
	"pocketsecret/middleware"
	"pocketsecret/repository"
	"pocketsecret/security"
)

type GoogleOAuthHandler struct {
	cfg    config.Config
	tokens *security.TokenManager
	repo   *repository.GoogleCalendarRepository
	users  *repository.UserRepository
	oauth  *oauth2.Config
	login  *oauth2.Config // то же и ещё имя: при входе из него получается новый аккаунт
}

func NewGoogleOAuthHandler(cfg config.Config, repo *repository.GoogleCalendarRepository, users *repository.UserRepository, tm *security.TokenManager) *GoogleOAuthHandler {
	login := newGoogleOAuthConfig(cfg)
	login.Scopes = append(login.Scopes, "profile")
	return &GoogleOAuthHandler{cfg: cfg, tokens: tm, repo: repo, users: users, oauth: newGoogleOAuthConfig(cfg), login: login}
}

func newGoogleOAuthConfig(cfg config.Config) *oauth2.Config {
	endpoint := google.Endpoint
	if stub := cfg.GoogleStubURL; stub != "" {
		endpoint = oauth2.Endpoint{AuthURL: stub + "/o/oauth2/auth", TokenURL: stub + "/token"}
	}
	return &oauth2.Config{
		ClientID:     cfg.GoogleClientID,
		ClientSecret: cfg.GoogleClientSecret,
		RedirectURL:  cfg.GoogleRedirectURI,
		Scopes: []string{
			"openid",
			"email",
			"https://www.googleapis.com/auth/calendar.readonly",
			"https://www.googleapis.com/auth/calendar.events",
		},
		Endpoint: endpoint,
	}
}

func (h *GoogleOAuthHandler) configured() bool {
	return h.cfg.GoogleClientID != "" && h.cfg.GoogleClientSecret != "" && strings.TrimSpace(h.cfg.GoogleRedirectURI) != ""
}

// Start — пользователь уже вошёл в приложение (HttpOnly cookie refresh_token).
func (h *GoogleOAuthHandler) Start(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// Сюда приходят обычной ссылкой, поэтому любой отказ — это страница приложения, а не текст ошибки на белом.
	if !h.configured() {
		h.redirectError(w, r, "not_configured")
		return
	}
	session, ok := h.session(r)
	if !ok {
		http.Redirect(w, r, h.appURL("/login", nil), http.StatusFound)
		return
	}
	state, err := h.tokens.IssueGoogleOAuthState(session.UserID)
	if err != nil {
		http.Error(w, "failed to issue state", http.StatusInternalServerError)
		return
	}
	opts := []oauth2.AuthCodeOption{
		oauth2.AccessTypeOffline,
		oauth2.SetAuthURLParam("prompt", "consent"),
	}
	authURL := h.oauth.AuthCodeURL(state, opts...)
	http.Redirect(w, r, authURL, http.StatusFound)
}

// session — кто вошёл в этом браузере (по HttpOnly-cookie).
func (h *GoogleOAuthHandler) session(r *http.Request) (*security.Claims, bool) {
	cookie, err := r.Cookie("refresh_token")
	if err != nil {
		return nil, false
	}
	claims, err := h.tokens.ParseRefreshToken(cookie.Value)
	return claims, err == nil
}

// Callback — сюда Google возвращает и после привязки календаря, и после входа: адрес возврата
// в настройках Google один, а различает их параметр state.
func (h *GoogleOAuthHandler) Callback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.configured() {
		h.redirectError(w, r, "not_configured")
		return
	}
	q := r.URL.Query()
	if st, err := h.tokens.ParseGoogleLoginState(q.Get("state")); err == nil {
		h.finishLogin(w, r, st)
		return
	}
	if errMsg := q.Get("error"); errMsg != "" {
		h.redirectError(w, r, errMsg)
		return
	}
	code := q.Get("code")
	state := q.Get("state")
	if code == "" || state == "" {
		h.redirectError(w, r, "missing_code")
		return
	}
	stClaims, err := h.tokens.ParseGoogleOAuthState(state)
	if err != nil {
		h.redirectError(w, r, "bad_state")
		return
	}
	// Завершить привязку должен тот же человек, который её начал. Иначе злоумышленник пришлёт жертве
	// свою ссылку на согласие Google и получит доступ к её календарю.
	session, ok := h.session(r)
	if !ok || session.UserID != stClaims.UserID {
		h.redirectError(w, r, "bad_state")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	// Отозванная сессия не должна успеть привязать к аккаунту чужой календарь.
	if user, err := h.users.FindByID(ctx, session.UserID); err != nil || user == nil || !session.IssuedSince(user.SessionsValidAfter) {
		h.redirectError(w, r, "bad_state")
		return
	}

	tok, err := h.oauth.Exchange(ctx, code)
	if err != nil {
		log.Printf("google oauth exchange: %v", err)
		h.redirectError(w, r, "exchange_failed")
		return
	}
	userInfo, err := h.fetchUserInfo(ctx, tok.AccessToken)
	if err != nil {
		log.Printf("google userinfo: %v", err)
		h.redirectError(w, r, "userinfo_failed")
		return
	}
	refresh := ""
	if tok.RefreshToken != "" {
		refresh = tok.RefreshToken
	}
	if err := h.repo.Upsert(ctx, stClaims.UserID, userInfo.Sub, userInfo.Email, refresh); err != nil {
		log.Printf("google upsert: %v", err)
		h.redirectError(w, r, "save_failed")
		return
	}
	h.redirectSuccess(w, r)
}

func (h *GoogleOAuthHandler) Status(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !h.configured() {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"configured": false,
			"linked":     false,
		})
		return
	}
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	link, err := h.repo.GetByUserID(r.Context(), userID)
	if err != nil {
		http.Error(w, "failed to load link", http.StatusInternalServerError)
		return
	}
	if link == nil || !link.HasRefresh {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"configured": true,
			"linked":     false,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"configured":        true,
		"linked":            true,
		"google_email":      link.EmailHint,
		"has_refresh_token": link.HasRefresh,
	})
}

// Подключили — ведём на «Сегодня»: человек сразу видит свои дела. Не вышло — в профиль, где можно повторить.
func (h *GoogleOAuthHandler) redirectSuccess(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, h.appURL("/app", url.Values{"google": {"connected"}}), http.StatusFound)
}

func (h *GoogleOAuthHandler) redirectError(w http.ResponseWriter, r *http.Request, reason string) {
	http.Redirect(w, r, h.appURL("/profile", url.Values{"google": {"error"}, "reason": {reason}}), http.StatusFound)
}

// appURL — адрес экрана приложения.
func (h *GoogleOAuthHandler) appURL(path string, query url.Values) string {
	base := strings.TrimSuffix(strings.TrimSpace(h.cfg.AllowedOrigin), "/")
	if base == "" {
		base = "http://localhost:5173"
	}
	if len(query) == 0 {
		return base + path
	}
	return base + path + "?" + query.Encode()
}

type googleUserInfo struct {
	Sub           string `json:"sub"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
	// Domain заполнен у рабочих аккаунтов (Google Workspace).
	Domain string `json:"hd"`
}

func (h *GoogleOAuthHandler) fetchUserInfo(ctx context.Context, accessToken string) (*googleUserInfo, error) {
	base := "https://www.googleapis.com"
	if h.cfg.GoogleStubURL != "" {
		base = h.cfg.GoogleStubURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/oauth2/v3/userinfo", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("userinfo bad status")
	}
	var out googleUserInfo
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	return &out, nil
}
