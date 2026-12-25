package handlers

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"pocketsecret/assistant"
	"pocketsecret/gcal"
	"pocketsecret/repository"
)

// xpPerEvent — опыт за выполненное дело.
const xpPerEvent int64 = 25

const calendarTimeout = 45 * time.Second

// CalendarEventsHandler — события пользователя: список, перенос, удаление и отметки о выполнении.
type CalendarEventsHandler struct {
	access      *CalendarAccess
	users       *repository.UserRepository
	completions *repository.CalendarCompletionRepository
}

// NewCalendarEventsHandler собирает обработчик.
func NewCalendarEventsHandler(access *CalendarAccess, users *repository.UserRepository, completions *repository.CalendarCompletionRepository) *CalendarEventsHandler {
	return &CalendarEventsHandler{access: access, users: users, completions: completions}
}

// eventDTO — событие вместе с отметкой о выполнении, которую Google не хранит.
type eventDTO struct {
	gcal.Event
	Completed bool `json:"completed"`
}

// ListEvents GET /api/calendar/events?timeMin=RFC3339&timeMax=RFC3339
func (h *CalendarEventsHandler) ListEvents(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	from, err1 := time.Parse(time.RFC3339, strings.TrimSpace(q.Get("timeMin")))
	to, err2 := time.Parse(time.RFC3339, strings.TrimSpace(q.Get("timeMax")))
	if err1 != nil || err2 != nil || !to.After(from) {
		writeError(w, http.StatusBadRequest, "bad_range", "Неверный промежуток дат.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), calendarTimeout)
	defer cancel()

	acc, err := h.access.account(ctx, userID)
	switch err {
	case nil:
	case errGoogleOff, errGoogleNotLinked: // не ошибка: экран предложит подключить календарь
		writeJSON(w, http.StatusOK, map[string]interface{}{"linked": false, "events": []eventDTO{}})
		return
	default:
		fail(w, "calendar account", err)
		return
	}
	events, err := h.access.List(ctx, acc, from, to)
	if err != nil {
		problem := assistant.CalendarProblem(err)
		if problem.Code == "google_access" {
			writeJSON(w, http.StatusOK, map[string]interface{}{"linked": false, "access_lost": true, "events": []eventDTO{}})
			return
		}
		fail(w, "calendar list", problem)
		return
	}
	ids := make([]string, len(events))
	for i := range events {
		ids[i] = events[i].ID
	}
	done, err := h.completions.CompletedEventIDs(ctx, userID, ids)
	if err != nil {
		fail(w, "calendar completions", err)
		return
	}
	out := make([]eventDTO, len(events))
	for i, ev := range events {
		out[i] = eventDTO{Event: ev, Completed: done[ev.ID]}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"linked": true, "events": out})
}

// event — общее начало для действий над одним событием: чьё оно и какой у него id.
func (h *CalendarEventsHandler) event(w http.ResponseWriter, r *http.Request) (userID int64, acc gcal.Account, id string, ok bool) {
	userID, ok = currentUser(w, r)
	if !ok {
		return 0, acc, "", false
	}
	id = strings.TrimSpace(r.PathValue("id"))
	if id == "" || len(id) > 1024 {
		writeError(w, http.StatusBadRequest, "bad_id", "Неизвестное событие.")
		return 0, acc, "", false
	}
	acc, err := h.access.account(r.Context(), userID)
	if err != nil {
		fail(w, "calendar account", err)
		return 0, acc, "", false
	}
	return userID, acc, id, true
}

// DeleteEvent DELETE /api/calendar/events/{id}
func (h *CalendarEventsHandler) DeleteEvent(w http.ResponseWriter, r *http.Request) {
	_, acc, id, ok := h.event(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), calendarTimeout)
	defer cancel()
	// Уже удалено — значит, цель достигнута: так бывает, если ответ на первый запрос потерялся.
	if err := h.access.Delete(ctx, acc, id); err != nil && !errors.Is(err, gcal.ErrNotFound) {
		fail(w, "calendar delete", assistant.CalendarProblem(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

type updateEventBody struct {
	Title   *string `json:"title"`
	Start   string  `json:"start"` // RFC3339
	End     string  `json:"end"`
	Day     string  `json:"day"` // YYYY-MM-DD: перенос события на весь день
	EndDay  string  `json:"end_day"`
	ColorID *string `json:"color_id"`
	TZ      string  `json:"tz"`
}

// UpdateEvent PATCH /api/calendar/events/{id} — меняет только присланные поля.
func (h *CalendarEventsHandler) UpdateEvent(w http.ResponseWriter, r *http.Request) {
	userID, acc, id, ok := h.event(w, r)
	if !ok {
		return
	}
	var body updateEventBody
	if !decode(w, r, &body) {
		return
	}
	patch := gcal.Patch{ColorID: body.ColorID}
	if body.Title != nil {
		title := strings.TrimSpace(*body.Title)
		if title == "" || utf8.RuneCountInString(title) > assistant.MaxTitleRunes {
			writeError(w, http.StatusBadRequest, "bad_title", "Название должно быть от 1 до 200 символов.")
			return
		}
		patch.Title = &title
	}
	if body.ColorID != nil && !validColorID(*body.ColorID) {
		writeError(w, http.StatusBadRequest, "bad_color", "Неизвестный цвет.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), calendarTimeout)
	defer cancel()
	if body.Start != "" || body.End != "" {
		start, err1 := time.Parse(time.RFC3339, body.Start)
		end, err2 := time.Parse(time.RFC3339, body.End)
		if err1 != nil || err2 != nil || !end.After(start) {
			writeError(w, http.StatusBadRequest, "bad_range", "Конец должен быть позже начала.")
			return
		}
		user, err := h.users.FindByID(ctx, userID)
		if err != nil {
			fail(w, "calendar update user", err)
			return
		}
		loc, name := zone(body.TZ, user)
		start, end = start.In(loc), end.In(loc)
		patch.Start, patch.End, patch.TimeZone = &start, &end, name
	}
	if patch.Start == nil && (body.Day != "" || body.EndDay != "") {
		day, err1 := time.Parse(time.DateOnly, body.Day)
		end, err2 := time.Parse(time.DateOnly, body.EndDay)
		if err1 != nil || err2 != nil || !end.After(day) {
			writeError(w, http.StatusBadRequest, "bad_range", "Неверные даты.")
			return
		}
		patch.Day, patch.EndDay = body.Day, body.EndDay
	}
	if patch.Title == nil && patch.Start == nil && patch.Day == "" && patch.ColorID == nil {
		writeError(w, http.StatusBadRequest, "empty", "Нечего менять.")
		return
	}
	ev, err := h.access.Update(ctx, acc, id, patch)
	if err != nil {
		fail(w, "calendar update", assistant.CalendarProblem(err))
		return
	}
	done, err := h.completions.CompletedEventIDs(ctx, userID, []string{ev.ID})
	if err != nil {
		fail(w, "calendar completions", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "event": eventDTO{Event: ev, Completed: done[ev.ID]}})
}

// CompleteEvent POST /api/calendar/events/{id}/complete — отмечает выполненным и начисляет опыт.
func (h *CalendarEventsHandler) CompleteEvent(w http.ResponseWriter, r *http.Request) {
	userID, acc, id, ok := h.event(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), calendarTimeout)
	defer cancel()
	// Опыт даётся только за настоящие события, поэтому сначала убеждаемся, что оно есть в календаре.
	if _, err := h.access.Get(ctx, acc, id); err != nil {
		fail(w, "calendar get", assistant.CalendarProblem(err))
		return
	}
	h.setCompleted(ctx, w, userID, id, true)
}

// UncompleteEvent DELETE /api/calendar/events/{id}/complete — снимает отметку, поставленную по ошибке.
func (h *CalendarEventsHandler) UncompleteEvent(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), calendarTimeout)
	defer cancel()
	h.setCompleted(ctx, w, userID, strings.TrimSpace(r.PathValue("id")), false)
}

func (h *CalendarEventsHandler) setCompleted(ctx context.Context, w http.ResponseWriter, userID int64, id string, done bool) {
	changed, err := h.completions.SetCompleted(ctx, userID, id, done, xpPerEvent)
	if err != nil {
		fail(w, "calendar complete", err)
		return
	}
	u, err := h.users.FindByID(ctx, userID)
	if err != nil || u == nil {
		fail(w, "calendar complete user", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok": true, "already_completed": done && !changed, "user": publicUserJSON(u),
	})
}
