package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"pocketsecret/assistant"
	"pocketsecret/config"
	"pocketsecret/middleware"
	"pocketsecret/models"
	"pocketsecret/quickadd"
	"pocketsecret/repository"
)

// TasksHandler добавляет дела: разбор на лету, быстрое создание и планирование через ИИ.
type TasksHandler struct {
	cfg       config.Config
	access    *CalendarAccess
	users     *repository.UserRepository
	assistant *assistant.Service
	jobs      *jobRunner

	parseLimit  *middleware.RateLimiter // разбор идёт на каждую паузу в наборе текста
	tryLimit    *middleware.RateLimiter // то же для гостей, но по IP и строже
	createLimit *middleware.RateLimiter
	aiLimit     *middleware.RateLimiter // дневной лимит считает созданные дела, а модель платная и за «расскажи анекдот»
}

// NewTasksHandler собирает обработчик.
func NewTasksHandler(cfg config.Config, access *CalendarAccess, users *repository.UserRepository, svc *assistant.Service, jobs *repository.SmartTaskJobRepository) *TasksHandler {
	return &TasksHandler{
		cfg: cfg, access: access, users: users, assistant: svc, jobs: newJobRunner(jobs),
		parseLimit:  middleware.NewRateLimiter(300, time.Minute),
		tryLimit:    middleware.NewRateLimiter(120, time.Minute),
		createLimit: middleware.NewRateLimiter(60, time.Minute),
		aiLimit:     middleware.NewRateLimiter(30, time.Hour),
	}
}

// Drain перестаёт брать новые задачи ИИ и ждёт начатые: деплой не должен обрывать их на полуслове.
// Остальное сервер в это время обслуживает как обычно.
func (h *TasksHandler) Drain(ctx context.Context) { h.jobs.drain(ctx) }

// ─── Дело в запросах и ответах ─────────────────────────────────────────────

// taskDTO — разобранное дело. /parse его отдаёт, клиент может поправить любое поле
// и вернуть тем же видом в /events.
type taskDTO struct {
	Title    string `json:"title"`
	Date     string `json:"date,omitempty"`     // YYYY-MM-DD; пусто — любой ближайший день
	Until    string `json:"until,omitempty"`    // «до пятницы»
	Flexible bool   `json:"flexible,omitempty"` // «на следующей неделе»: день можно двигать вперёд
	Time     string `json:"time,omitempty"`     // HH:MM; пусто — подобрать
	After    string `json:"after,omitempty"`    // «после 18:00»
	Deadline string `json:"deadline,omitempty"` // «до 18:00»
	Duration int    `json:"duration,omitempty"` // минуты
	Guess    int    `json:"guess,omitempty"`    // прикидка длительности, если её не назвали
	Part     string `json:"part,omitempty"`
	AllDay   bool   `json:"all_day,omitempty"`
	High     bool   `json:"high,omitempty"`
	Follows  bool   `json:"follows,omitempty"`
	ColorID  string `json:"color_id,omitempty"`
}

type spanDTO struct {
	From int    `json:"from"`
	To   int    `json:"to"`
	Kind string `json:"kind"`
}

func toDTO(t quickadd.Task) taskDTO {
	d := taskDTO{
		Title: t.Title, Date: dateText(t.Date), Until: dateText(t.Due), Flexible: t.SoftDate,
		Time: minuteText(t.Start), After: minuteText(t.After), Deadline: minuteText(t.Deadline),
		Duration: t.Duration, Part: string(t.Part), AllDay: t.AllDay, High: t.High, Follows: t.Follows,
	}
	if t.Duration == 0 && !t.AllDay {
		d.Guess = quickadd.Guess(t.Title).Minutes
	}
	return d
}

var knownParts = map[quickadd.Part]bool{
	quickadd.PartAny: true, quickadd.PartMorning: true, quickadd.PartLunch: true, quickadd.PartDay: true,
	quickadd.PartAfternoon: true, quickadd.PartEvening: true, quickadd.PartLate: true, quickadd.PartNight: true,
}

// entry проверяет дело от клиента. Второе значение — что не так, словами для человека.
func (d taskDTO) entry(loc *time.Location) (assistant.Entry, string) {
	e := assistant.Entry{Color: strings.TrimSpace(d.ColorID)}
	t := &e.Task
	t.Title = strings.TrimSpace(d.Title)
	switch {
	case t.Title == "":
		return e, "Напишите, что нужно сделать."
	case utf8.RuneCountInString(t.Title) > assistant.MaxTitleRunes:
		return e, "Слишком длинное название."
	case d.Duration < 0 || d.Duration > 24*60:
		return e, "Дело не может длиться больше суток."
	case e.Color != "" && !validColorID(e.Color):
		return e, "Неизвестный цвет."
	}
	ok := true
	date := func(s string) time.Time {
		if s == "" {
			return time.Time{}
		}
		v, err := time.ParseInLocation(time.DateOnly, s, loc)
		ok = ok && err == nil
		return v
	}
	minute := func(s string) int {
		if s == "" {
			return quickadd.NoTime
		}
		v, err := time.Parse("15:04", s)
		ok = ok && err == nil
		return v.Hour()*60 + v.Minute()
	}
	t.Date, t.Due, t.SoftDate = date(d.Date), date(d.Until), d.Flexible && d.Date != ""
	t.Start, t.After, t.Deadline = minute(d.Time), minute(d.After), minute(d.Deadline)
	t.Duration, t.Part, t.AllDay, t.High, t.Follows = d.Duration, quickadd.Part(d.Part), d.AllDay, d.High, d.Follows
	if !ok || !knownParts[t.Part] {
		return e, "Не понял дату или время."
	}
	return e, ""
}

func dateText(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.DateOnly)
}

func minuteText(m int) string {
	if m == quickadd.NoTime {
		return ""
	}
	return time.Date(2000, 1, 1, 0, m, 0, 0, time.UTC).Format("15:04")
}

func validColorID(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n >= 1 && n <= 11
}

// ─── Маршруты ──────────────────────────────────────────────────────────────

type parseRequest struct {
	Text string `json:"text"`
	TZ   string `json:"tz"`
}

// Parse POST /api/calendar/parse — что приложение поняло из текста. Ни Google, ни ИИ не трогает,
// поэтому отвечает за миллисекунды и годится для подсказок во время набора.
func (h *TasksHandler) Parse(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	h.parse(w, r, h.parseLimit, strconv.FormatInt(userID, 10), assistant.MaxTextRunes)
}

// Try POST /api/try — тот же разбор для гостя на главной странице: можно попробовать ввод до регистрации.
func (h *TasksHandler) Try(w http.ResponseWriter, r *http.Request) {
	h.parse(w, r, h.tryLimit, clientIP(r), maxTryRunes)
}

// maxTryRunes — длиннее фразу на пробу не пишут.
const maxTryRunes = 300

func (h *TasksHandler) parse(w http.ResponseWriter, r *http.Request, limit *middleware.RateLimiter, who string, runes int) {
	if !limit.Allow(who) {
		writeError(w, http.StatusTooManyRequests, "slow_down", "Слишком часто. Подождите минуту.")
		return
	}
	var body parseRequest
	if !decode(w, r, &body) {
		return
	}
	loc, _ := zone(body.TZ, nil)
	res := quickadd.Parse(clip(body.Text, runes), time.Now().In(loc))

	tasks := make([]taskDTO, 0, len(res.Tasks))
	for _, t := range res.Tasks {
		tasks = append(tasks, toDTO(t))
	}
	spans := make([]spanDTO, 0, len(res.Spans))
	for _, s := range res.Spans {
		spans = append(spans, spanDTO(s))
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ready": res.Ready, "reason": res.Reason, "tasks": tasks, "spans": spans,
	})
}

type createRequest struct {
	Tasks []taskDTO `json:"tasks"`
	TZ    string    `json:"tz"`
	// RequestID клиент придумывает один раз на отправку и повторяет, если связь оборвалась:
	// тогда вторая попытка вернёт уже созданные события, а не сделает дубли.
	RequestID string `json:"request_id"`
}

// Create POST /api/calendar/events — создаёт дела без ИИ. Если время не названо, подбирает свободное.
func (h *TasksHandler) Create(w http.ResponseWriter, r *http.Request) {
	var body createRequest
	userID, ok := currentUser(w, r)
	if !ok || !decode(w, r, &body) {
		return
	}
	person, _, err := h.person(r.Context(), userID, body.TZ)
	if err != nil {
		fail(w, "create event", err)
		return
	}
	entries := make([]assistant.Entry, 0, len(body.Tasks))
	for i, d := range body.Tasks {
		e, wrong := d.entry(person.Location)
		if wrong != "" {
			writeError(w, http.StatusBadRequest, "bad_task", wrong)
			return
		}
		if rid := clip(strings.TrimSpace(body.RequestID), 64); rid != "" {
			e.Key = fmt.Sprintf("request:%d:%s:%d", userID, rid, i)
		}
		entries = append(entries, e)
	}
	h.add(w, r, person, entries)
}

func (h *TasksHandler) add(w http.ResponseWriter, r *http.Request, p assistant.Person, entries []assistant.Entry) {
	if !h.createLimit.Allow(strconv.FormatInt(p.Account.UserID, 10)) {
		writeError(w, http.StatusTooManyRequests, "slow_down", "Слишком много дел подряд. Подождите минуту.")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	out, err := h.assistant.Add(ctx, p, entries)
	if err != nil {
		fail(w, "add tasks", err)
		return
	}
	writeJSON(w, http.StatusCreated, outcomeJSON(out, nil))
}

type smartRequest struct {
	Text string `json:"text"`
	TZ   string `json:"tz"`
	Mode string `json:"mode"` // "ai" — сразу к модели; иначе сначала быстрый разбор
}

// Smart POST /api/calendar/smart-task — дело свободным текстом. Простое создаётся сразу (201),
// сложное уходит модели в фоне (202 и job_id).
func (h *TasksHandler) Smart(w http.ResponseWriter, r *http.Request) {
	var body smartRequest
	userID, ok := currentUser(w, r)
	if !ok || !decode(w, r, &body) {
		return
	}
	text := strings.TrimSpace(body.Text)
	switch n := utf8.RuneCountInString(text); {
	case n == 0:
		writeError(w, http.StatusBadRequest, "empty", "Напишите, что нужно сделать.")
		return
	case n > assistant.MaxTextRunes:
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", "Слишком длинный текст. Разбейте его на части.")
		return
	}
	person, user, err := h.person(r.Context(), userID, body.TZ)
	if err != nil {
		fail(w, "smart task", err)
		return
	}
	if body.Mode != "ai" {
		if res := quickadd.Parse(text, h.assistant.Now(person)); res.Ready {
			h.add(w, r, person, assistant.Entries(res.Tasks))
			return
		}
	}
	h.startJob(w, r, person, user, text)
}

// person собирает всё, что планировщику нужно знать о человеке.
func (h *TasksHandler) person(ctx context.Context, userID int64, tz string) (assistant.Person, *models.User, error) {
	user, err := h.users.FindByID(ctx, userID)
	if err != nil {
		return assistant.Person{}, nil, err
	}
	if user == nil {
		return assistant.Person{}, nil, &assistant.Problem{Status: http.StatusUnauthorized, Code: "unauthorized", Message: "Войдите в аккаунт."}
	}
	acc, err := h.access.account(ctx, userID)
	if err != nil {
		return assistant.Person{}, nil, err
	}
	loc, name := zone(tz, user)
	return assistant.Person{
		Account: acc, Location: loc, TimeZone: name,
		Name: strings.TrimSpace(user.DisplayName), Bio: strings.TrimSpace(user.Bio),
		Note: user.PersonalizationNote, Chronotype: user.Chronotype,
		Limit: aiLimit(h.cfg, user.Plan),
	}, user, nil
}

// aiLimit — сколько дел в день можно создать через ИИ на этом тарифе.
func aiLimit(cfg config.Config, plan string) int {
	if isProPlan(plan) {
		if cfg.ProSmartTaskLimit > 0 {
			return cfg.ProSmartTaskLimit
		}
		return 15
	}
	if cfg.FreeSmartTaskLimit > 0 {
		return cfg.FreeSmartTaskLimit
	}
	return 3
}

// outcomeJSON — ответ о созданных делах. events клиент сразу ставит на экран, без перезагрузки календаря.
func outcomeJSON(o assistant.Outcome, quota *quotaState) map[string]interface{} {
	out := map[string]interface{}{"ok": true, "source": o.Source, "tasks": o.Items, "events": o.Events()}
	if o.Failed > 0 {
		out["failed"] = o.Failed
	}
	if len(o.Skipped) > 0 {
		out["skipped"] = o.Skipped // не вошли в дневной лимит ИИ
	}
	if o.Unchecked {
		out["unchecked"] = true // занятость не прочитана: дела могли лечь поверх других
	}
	if quota != nil {
		out["smart_tasks_today"] = quota
	}
	return out
}

func clip(s string, runes int) string {
	if utf8.RuneCountInString(s) <= runes {
		return s
	}
	return string([]rune(s)[:runes])
}
