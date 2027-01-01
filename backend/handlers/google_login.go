package handlers

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/oauth2"

	"pocketsecret/models"
	"pocketsecret/repository"
	"pocketsecret/security"
)

const (
	loginCookie     = "google_login"
	loginCookiePath = "/api/auth/google"
	loginTTL        = 15 * time.Minute

	scopeCalendarEvents = "https://www.googleapis.com/auth/calendar.events"
)

// Почему вход не состоялся. Текст ошибки — код для страницы входа, фразу подбирает она.
var (
	errLoginNoAccount = errors.New("no_account") // аккаунта нет, а согласия на обработку данных человек не давал
	errLoginTaken     = errors.New("email_taken")
)

// StartLogin GET /api/auth/google/login?new=1&tz=Europe/Moscow — вход и регистрация через Google.
// new=1 присылает форма регистрации: согласия отмечены, аккаунт можно создать.
func (h *GoogleOAuthHandler) StartLogin(w http.ResponseWriter, r *http.Request) {
	if !h.configured() {
		h.loginError(w, r, "not_configured")
		return
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		h.loginError(w, r, "internal")
		return
	}
	nonce := hex.EncodeToString(raw)
	_, tz := zone(r.URL.Query().Get("tz"), nil)
	state, err := h.tokens.IssueGoogleLoginState(security.LoginState{Nonce: nonce, New: r.URL.Query().Get("new") == "1", Timezone: tz}, loginTTL)
	if err != nil {
		h.loginError(w, r, "internal")
		return
	}
	h.setLoginCookie(w, nonce, int(loginTTL.Seconds()))
	// Согласие Google спросит сам, когда оно нужно. prompt=consent показывал бы его при каждом входе.
	http.Redirect(w, r, h.login.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.SetAuthURLParam("prompt", "select_account")), http.StatusFound)
}

func (h *GoogleOAuthHandler) setLoginCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: loginCookie, Value: value, Path: loginCookiePath, MaxAge: maxAge,
		HttpOnly: true, Secure: h.cfg.CookieSecure, SameSite: http.SameSiteLaxMode,
	})
}

func (h *GoogleOAuthHandler) finishLogin(w http.ResponseWriter, r *http.Request, st *security.LoginState) {
	cookie, err := r.Cookie(loginCookie)
	if err != nil || subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(st.Nonce)) != 1 {
		h.loginError(w, r, "bad_state")
		return
	}
	h.setLoginCookie(w, "", -1)
	q := r.URL.Query()
	if reason := q.Get("error"); reason != "" {
		h.loginError(w, r, reason)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	tok, err := h.login.Exchange(ctx, q.Get("code"))
	if err != nil {
		log.Printf("google login exchange: %v", err)
		h.loginError(w, r, "exchange_failed")
		return
	}
	info, err := h.fetchUserInfo(ctx, tok.AccessToken)
	if err != nil {
		log.Printf("google login userinfo: %v", err)
		h.loginError(w, r, "userinfo_failed")
		return
	}
	if info.Sub == "" || info.Email == "" || !info.EmailVerified {
		h.loginError(w, r, "no_email")
		return
	}
	user, reset, err := h.loginUser(ctx, info, st)
	switch {
	case errors.Is(err, errLoginNoAccount), errors.Is(err, errLoginTaken):
		h.loginError(w, r, err.Error())
		return
	case err != nil:
		log.Printf("google login user: %v", err)
		h.loginError(w, r, "internal")
		return
	}
	// Календарь — удобство, а не условие входа: не сохранился — приложение предложит подключить.
	if err := h.linkOnLogin(ctx, user.ID, info, tok); err != nil {
		log.Printf("google login calendar: %v", err)
	}
	_ = h.users.TouchLogin(ctx, user.ID)
	if err := setSessionCookie(w, h.cfg, h.tokens, user.ID); err != nil {
		h.loginError(w, r, "internal")
		return
	}
	query := url.Values{"google": {"in"}}
	if reset {
		query.Set("reason", "password_reset")
	}
	http.Redirect(w, r, h.appURL("/login", query), http.StatusFound)
}

// loginUser находит или создаёт того, кто пришёл из Google. reset — прежний пароль аккаунта больше не действует.
func (h *GoogleOAuthHandler) loginUser(ctx context.Context, info *googleUserInfo, st *security.LoginState) (user *models.User, reset bool, err error) {
	// Уже входил так.
	if user, err = h.users.FindByGoogleSub(ctx, info.Sub); user != nil || err != nil {
		return user, false, err
	}
	// Вошёл по паролю и подключил этот календарь: владение Google он тогда уже подтвердил.
	owner, err := h.repo.UserIDBySub(ctx, info.Sub)
	if err != nil {
		return nil, false, err
	}
	if owner != 0 {
		user, err = h.users.FindByID(ctx, owner)
		if user != nil || err != nil {
			return user, false, err
		}
	}
	user, err = h.users.FindByEmail(ctx, info.Email)
	if err != nil {
		return nil, false, err
	}
	if user != nil {
		return h.claimByEmail(ctx, user, info)
	}
	if !st.New {
		return nil, false, errLoginNoAccount
	}
	_, tz := zone(st.Timezone, nil)
	user, err = h.users.CreateGoogle(ctx, info.Sub, info.Email, googleName(info), tz)
	if errors.Is(err, repository.ErrUserExists) { // две вкладки сразу: вторая находит то, что создала первая
		if user, err = h.users.FindByGoogleSub(ctx, info.Sub); user == nil && err == nil {
			err = errLoginTaken
		}
	}
	return user, false, err
}

// claimByEmail — аккаунт с такой почтой уже есть. Почту при регистрации никто не проверял, поэтому завести его мог
// и не владелец. Отдаём аккаунт, только если Google ручается за почту прямо сейчас и чужого календаря в нём нет:
// иначе дела человека записывались бы к тому, кто занял его адрес.
func (h *GoogleOAuthHandler) claimByEmail(ctx context.Context, user *models.User, info *googleUserInfo) (*models.User, bool, error) {
	link, err := h.repo.GetByUserID(ctx, user.ID)
	if err != nil {
		return nil, false, err
	}
	if link != nil || !info.ownsEmail() {
		return nil, false, errLoginTaken
	}
	cut := security.SessionCut()
	given, err := h.users.GiveToGoogle(ctx, user.ID, info.Sub, cut)
	if err != nil {
		return nil, false, err
	}
	if !given {
		return nil, false, errLoginTaken
	}
	h.tokens.RevokeAccess(user.ID, cut)
	return user, user.PasswordHash != "", nil
}

// ownsEmail — Google сам выдаёт эту почту. Для прочих адресов (аккаунт Google на почте Яндекса) он подтверждал
// владение когда-то раньше: ящик с тех пор мог перейти к другому.
func (i *googleUserInfo) ownsEmail() bool {
	return i.Domain != "" || strings.HasSuffix(strings.ToLower(i.Email), "@gmail.com")
}

func googleName(info *googleUserInfo) string {
	name := strings.TrimSpace(info.Name)
	if utf8.RuneCountInString(name) < 2 {
		name = info.Email
	}
	return strings.TrimSpace(clip(name, 80))
}

// linkOnLogin подключает календарь того же Google. Уже подключённый другой календарь не меняет:
// человек мог нарочно выбрать рабочий.
func (h *GoogleOAuthHandler) linkOnLogin(ctx context.Context, userID int64, info *googleUserInfo, tok *oauth2.Token) error {
	// В окне Google можно войти и снять галочку с календаря.
	if scope, _ := tok.Extra("scope").(string); scope != "" && !slices.Contains(strings.Fields(scope), scopeCalendarEvents) {
		return nil
	}
	owner, err := h.repo.UserIDBySub(ctx, info.Sub)
	if err != nil || (owner != 0 && owner != userID) {
		return err
	}
	link, err := h.repo.GetByUserID(ctx, userID)
	if err != nil || (link != nil && link.GoogleSub != info.Sub) {
		return err
	}
	if tok.RefreshToken == "" { // Google присылает его только вместе с согласием; сохранённый остаётся в силе
		return nil
	}
	return h.repo.Upsert(ctx, userID, info.Sub, info.Email, tok.RefreshToken)
}

func (h *GoogleOAuthHandler) loginError(w http.ResponseWriter, r *http.Request, reason string) {
	query := url.Values{"google": {"error"}, "reason": {reason}}
	if reason == errLoginNoAccount.Error() {
		query.Set("new", "1") // сразу показываем регистрацию: там согласия
	}
	http.Redirect(w, r, h.appURL("/login", query), http.StatusFound)
}

// revoke просит Google забыть выданный нам доступ.
func (h *GoogleOAuthHandler) revoke(ctx context.Context, refreshToken string) error {
	base := "https://oauth2.googleapis.com"
	if h.cfg.GoogleStubURL != "" {
		base = h.cfg.GoogleStubURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/revoke", strings.NewReader(url.Values{"token": {refreshToken}}.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("google revoke: " + resp.Status)
	}
	return nil
}
