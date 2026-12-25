package handlers

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"pocketsecret/assistant"
	"pocketsecret/middleware"
	"pocketsecret/models"
	"pocketsecret/repository"
)

// maxBody — тело обычного JSON-запроса. Больше приложению не нужно, а без предела один запрос может занять всю память.
const maxBody = 64 << 10

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// errorBody — единый вид ошибки: error — код для программы, detail — фраза для человека.
type errorBody struct {
	Error  string      `json:"error"`
	Detail string      `json:"detail"`
	Quota  *quotaState `json:"smart_tasks_today,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code, detail string) {
	writeJSON(w, status, errorBody{Error: code, Detail: detail})
}

// fail отвечает на ошибку: ожидаемую показывает человеку, неожиданную пишет в журнал и скрывает подробности.
func fail(w http.ResponseWriter, where string, err error) {
	var p *assistant.Problem
	if errors.As(err, &p) {
		writeError(w, p.Status, p.Code, p.Message)
		return
	}
	log.Printf("%s: %v", where, err)
	writeError(w, http.StatusInternalServerError, "internal", "На сервере что-то сломалось. Попробуйте ещё раз.")
}

// decode читает JSON-тело; при ошибке сам отвечает клиенту и возвращает false.
func decode(w http.ResponseWriter, r *http.Request, dst interface{}) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "too_large", "Слишком длинный текст.")
			return false
		}
		writeError(w, http.StatusBadRequest, "bad_json", "Запрос не разобран.")
		return false
	}
	return true
}

// currentUser — id из токена. Маршруты за RequireAuth всегда его имеют.
func currentUser(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized", "Войдите в аккаунт.")
	}
	return id, ok
}

// zone выбирает таймзону: сначала та, в которой человек сейчас видит время на экране,
// потом из профиля, потом общая. «Завтра в 15:00» всегда означает 15:00 на его часах.
func zone(requested string, u *models.User) (*time.Location, string) {
	if tz := strings.TrimSpace(requested); tz != "" && tz != "Local" && len(tz) <= 64 {
		if loc, err := time.LoadLocation(tz); err == nil {
			return loc, tz
		}
	}
	return userLocation(u)
}

// ─── Дневной лимит ИИ ──────────────────────────────────────────────────────

type quotaState struct {
	Used     int    `json:"used"`
	Limit    int    `json:"limit"`
	ResetsAt string `json:"resets_at"`
}

func newQuotaState(used, limit int) *quotaState {
	return &quotaState{Used: used, Limit: limit, ResetsAt: repository.QuotaResetsAtUTC()}
}

func isProPlan(plan string) bool { return strings.EqualFold(strings.TrimSpace(plan), "pro") }
