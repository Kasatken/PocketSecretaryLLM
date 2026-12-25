package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"pocketsecret/assistant"
	"pocketsecret/middleware"
	"pocketsecret/quickadd"
	"pocketsecret/repository"
)

var backlogIdeaUUIDRe = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

var allowedBacklogColorIDs = map[string]struct{}{
	"1": {}, "2": {}, "3": {}, "4": {}, "5": {}, "6": {},
	"7": {}, "8": {}, "9": {}, "10": {}, "11": {},
}

// BacklogIdeasHandler — идеи без даты и их перенос в календарь.
type BacklogIdeasHandler struct {
	tasks   *TasksHandler
	backlog *repository.BacklogIdeaRepository
}

// NewBacklogIdeasHandler собирает обработчик. Дела создаёт через tasks — так же, как быстрый ввод.
func NewBacklogIdeasHandler(tasks *TasksHandler, backlog *repository.BacklogIdeaRepository) *BacklogIdeasHandler {
	return &BacklogIdeasHandler{tasks: tasks, backlog: backlog}
}

func backlogIdeaToJSON(row *repository.BacklogIdea) map[string]interface{} {
	return map[string]interface{}{
		"id":         row.ID,
		"body":       row.Body,
		"color_id":   row.ColorID,
		"tag":        row.Tag,
		"created_at": row.CreatedAt.UTC().Format(time.RFC3339),
	}
}

func validBacklogTag(s string) bool {
	if utf8.RuneCountInString(s) > 64 {
		return false
	}
	for _, r := range s {
		switch {
		case r == ' ' || r == '-' || r == '_' || r == '.':
			continue
		case unicode.IsLetter(r) || unicode.IsNumber(r):
			continue
		default:
			return false
		}
	}
	return true
}

func normalizeBacklogColorID(s string) string {
	c := strings.TrimSpace(s)
	if c == "" {
		return "1"
	}
	if _, ok := allowedBacklogColorIDs[c]; ok {
		return c
	}
	return ""
}

type createBacklogPayload struct {
	Body    string `json:"body"`
	ColorID string `json:"color_id"`
	Tag     string `json:"tag"`
}

type scheduleBacklogPayload struct {
	Date      string `json:"date"`       // YYYY-MM-DD; пусто — ближайший день с окном
	StartTime string `json:"start_time"` // HH:MM; пусто — подобрать свободное время
	Duration  int    `json:"duration"`   // минуты; 0 — прикинуть по названию
	TZ        string `json:"tz"`
}

// ListIdeas GET /api/backlog/ideas
func (h *BacklogIdeasHandler) ListIdeas(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	rows, err := h.backlog.ListByUser(ctx, userID)
	if err != nil {
		log.Printf("backlog list: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load ideas"})
		return
	}
	out := make([]map[string]interface{}, 0, len(rows))
	for i := range rows {
		out = append(out, backlogIdeaToJSON(&rows[i]))
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ideas": out})
}

// CreateIdea POST /api/backlog/ideas
func (h *BacklogIdeasHandler) CreateIdea(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var payload createBacklogPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	body := strings.TrimSpace(payload.Body)
	if body == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body is required"})
		return
	}
	if utf8.RuneCountInString(body) > 2000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body too long"})
		return
	}
	colorID := normalizeBacklogColorID(payload.ColorID)
	if colorID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid color_id"})
		return
	}
	tag := strings.TrimSpace(payload.Tag)
	if !validBacklogTag(tag) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid tag"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	row, err := h.backlog.Create(ctx, userID, body, colorID, tag)
	if err != nil {
		if errors.Is(err, repository.ErrBacklogLimitReached) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "too many ideas — удалите старые"})
			return
		}
		log.Printf("backlog create: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"idea": backlogIdeaToJSON(row)})
}

// DeleteIdea DELETE /api/backlog/ideas/{id}
func (h *BacklogIdeasHandler) DeleteIdea(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	userID, ok := middleware.UserIDFromContext(r.Context())
	if !ok {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" || !backlogIdeaUUIDRe.MatchString(id) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	okDel, err := h.backlog.Delete(ctx, userID, id)
	if err != nil {
		log.Printf("backlog delete: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to delete"})
		return
	}
	if !okDel {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ScheduleIdea POST /api/backlog/ideas/{id}/schedule — превращает стикер в событие.
// ИИ не нужен: если время не названо, планировщик сам находит свободное.
func (h *BacklogIdeasHandler) ScheduleIdea(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	if !backlogIdeaUUIDRe.MatchString(id) {
		writeError(w, http.StatusBadRequest, "bad_id", "Неизвестный стикер.")
		return
	}
	var payload scheduleBacklogPayload
	if !decode(w, r, &payload) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()

	idea, err := h.backlog.GetOwned(ctx, userID, id)
	if err != nil {
		fail(w, "backlog get", err)
		return
	}
	if idea == nil {
		writeError(w, http.StatusNotFound, "not_found", "Стикера уже нет — возможно, он запланирован в другой вкладке.")
		return
	}
	person, _, err := h.tasks.person(ctx, userID, payload.TZ)
	if err != nil {
		fail(w, "backlog schedule", err)
		return
	}
	entry, wrong := entryOf(quickadd.Draft{
		Title: clip(strings.TrimSpace(idea.Body), assistant.MaxTitleRunes), Date: strings.TrimSpace(payload.Date),
		Time: strings.TrimSpace(payload.StartTime), Duration: payload.Duration, ColorID: idea.ColorID,
	}, person.Location)
	if wrong != "" {
		writeError(w, http.StatusBadRequest, "bad_task", wrong)
		return
	}
	var note []string
	if full := strings.TrimSpace(idea.Body); utf8.RuneCountInString(full) > assistant.MaxTitleRunes {
		note = append(note, full) // в название столько не влезает, а стикера больше не будет
	}
	if tag := strings.TrimSpace(idea.Tag); tag != "" {
		note = append(note, "Тег: "+tag)
	}
	entry.Note = strings.Join(note, "\n\n")
	entry.Key = "idea:" + id // второе нажатие или повтор после обрыва связи не создадут дубль
	out, err := h.tasks.assistant.Add(ctx, person, []assistant.Entry{entry})
	if err != nil {
		fail(w, "backlog schedule", err)
		return
	}
	resp := outcomeJSON(out, nil)
	// Событие уже в календаре. Если стикер не удалился, повтор создал бы второе — поэтому не ошибка, а предупреждение.
	if _, err := h.backlog.Delete(ctx, userID, id); err != nil {
		log.Printf("backlog delete after schedule: %v", err)
		resp["warning"] = "Дело в календаре, но стикер не убрался. Удалите его вручную."
	}
	writeJSON(w, http.StatusCreated, resp)
}
