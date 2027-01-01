package handlers

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"time"

	"pocketsecret/security"
)

// deleteAccount DELETE /api/auth/me — удаляет аккаунт навсегда. Если есть пароль, его нужно подтвердить:
// открытая на чужом компьютере вкладка не должна стоить человеку аккаунта.
func (h *AuthHandler) deleteAccount(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	if !h.deleteLimiter.Allow(strconv.FormatInt(userID, 10)) {
		writeError(w, http.StatusTooManyRequests, "slow_down", "Слишком много попыток. Подождите минуту.")
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if !decode(w, r, &body) {
		return
	}
	user, err := h.users.FindByID(r.Context(), userID)
	if err != nil {
		fail(w, "delete account user", err)
		return
	}
	if user == nil {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Войдите в аккаунт.")
		return
	}
	if user.PasswordHash != "" && !security.CheckPassword(user.PasswordHash, body.Password) {
		writeError(w, http.StatusForbidden, "wrong_password", "Пароль не подошёл.") // не 401: он означал бы, что кончилась сессия
		return
	}
	// Токен читаем до удаления, а отзываем после: сорвётся удаление — календарь останется подключённым.
	token, err := h.google.repo.RefreshTokenByUserID(r.Context(), userID)
	if err != nil {
		fail(w, "delete account token", err)
		return
	}
	if err := h.users.Delete(r.Context(), userID); err != nil {
		fail(w, "delete account", err)
		return
	}
	h.tokens.RevokeAccess(userID, security.SessionCut().Add(time.Second)) // и те, что выданы в эту самую секунду
	removeOldAvatarFile(h.cfg.UploadDir, user.AvatarURL, userID)
	if token != "" {
		// Аккаунта уже нет, поэтому доводим до конца, даже если человек закрыл вкладку.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
		defer cancel()
		if err := h.google.revoke(ctx, token); err != nil {
			log.Printf("delete account: доступ Google не отозван: %v", err)
		}
	}
	clearSessionCookie(w, h.cfg)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
