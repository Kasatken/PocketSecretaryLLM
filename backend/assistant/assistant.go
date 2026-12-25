// Package assistant превращает сообщение человека в события календаря.
//
//	текст ─► quickadd ─► planner ─► gcal            быстрый путь: без ИИ, доли секунды
//	           └ не уверен ─► llm ─► planner ─► gcal  путь через модель: секунды, в фоне
//
// Оба пути сходятся в планировщике, поэтому правила одинаковы: подобранное время не пересекается
// с занятым, а названное человеком не двигается. Пакет не знает ни про HTTP, ни про SQL.
package assistant

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"pocketsecret/gcal"
	"pocketsecret/llm"
	"pocketsecret/planner"
	"pocketsecret/quickadd"
)

// Ограничения на одно сообщение.
const (
	MaxTextRunes  = 4000
	MaxTasks      = 12
	MaxTitleRunes = 200

	planDays = 7 // на сколько дней вперёд смотрим занятость
)

// Calendar — что нужно от календаря.
type Calendar interface {
	List(ctx context.Context, acc gcal.Account, from, to time.Time) ([]gcal.Event, error)
	InsertAll(ctx context.Context, acc gcal.Account, drafts []gcal.Draft) []gcal.Created
}

// Model — языковая модель.
type Model interface {
	Chat(ctx context.Context, r llm.Request) (string, error)
}

// Quota — дневной лимит дел, созданных через модель. Быстрый путь его не тратит.
type Quota interface {
	CountForDay(ctx context.Context, userID int64, day time.Time) (int, error)
	TryIncrementCapped(ctx context.Context, userID int64, day time.Time, delta, limit int) (int, bool, error)
	Decrement(ctx context.Context, userID int64, day time.Time, delta int) error
}

// Person — для кого планируем.
type Person struct {
	Account    gcal.Account
	Location   *time.Location
	TimeZone   string
	Name       string
	Bio        string
	Note       string // заметка «Персонализация»
	Chronotype string
	Limit      int // дневной лимит дел через модель
}

// Service — весь путь от текста до событий.
type Service struct {
	calendar  Calendar
	model     Model
	quota     Quota
	modelName string
	maxTokens int
	now       func() time.Time
}

// New собирает сервис.
func New(calendar Calendar, model Model, quota Quota, modelName string, maxTokens int) *Service {
	if modelName == "" {
		modelName = "openai/gpt-4o-mini"
	}
	if maxTokens <= 0 {
		maxTokens = 4096
	}
	return &Service{calendar: calendar, model: model, quota: quota, modelName: modelName, maxTokens: maxTokens, now: time.Now}
}

// Now — текущий момент в таймзоне человека.
func (s *Service) Now(p Person) time.Time { return s.now().In(p.Location) }

// Source — каким путём созданы дела.
type Source string

// Пути.
const (
	SourceQuick Source = "quick"
	SourceAI    Source = "ai"
)

// Outcome — что получилось.
type Outcome struct {
	Source    Source
	Items     []Item
	Skipped   []string // названия дел, которые не вошли в дневной лимит: их нельзя терять молча
	Unchecked bool     // занятость прочитать не удалось: дела могли лечь поверх других
	Failed    int      // сколько дел не записалось в календарь
	Used      int      // потрачено из лимита за сегодня (только для пути через модель)
}

// Events — созданные события.
func (o Outcome) Events() []gcal.Event {
	out := make([]gcal.Event, 0, len(o.Items))
	for _, it := range o.Items {
		if it.Event != nil {
			out = append(out, *it.Event)
		}
	}
	return out
}

// Item — одно дело и его место в календаре.
type Item struct {
	Title    string      `json:"title"`
	Date     string      `json:"date"`
	Time     string      `json:"time,omitempty"` // пусто — весь день
	EndTime  string      `json:"end_time,omitempty"`
	Kind     string      `json:"kind"` // task или break
	Priority string      `json:"priority,omitempty"`
	Reason   string      `json:"reasoning,omitempty"`
	Subtasks []string    `json:"subtasks,omitempty"`
	Picked   bool        `json:"picked,omitempty"` // время подобрали мы
	Moved    bool        `json:"moved,omitempty"`  // желаемое время было занято
	Clash    string      `json:"clash,omitempty"`  // с чем пересеклось названное время
	Event    *gcal.Event `json:"event,omitempty"`  // nil — записать не удалось
}

// Problem — ожидаемая неудача, о которой надо сказать человеку его словами.
type Problem struct {
	Status  int
	Code    string
	Message string
}

func (p *Problem) Error() string { return p.Code + ": " + p.Message }

func problem(status int, code, message string) *Problem {
	return &Problem{Status: status, Code: code, Message: message}
}

// CalendarProblem переводит ошибку календаря в сообщение для человека.
func CalendarProblem(err error) *Problem {
	switch {
	case errors.Is(err, gcal.ErrAccess):
		return problem(http.StatusConflict, "google_access", "Google закрыл доступ к календарю. Подключите его заново в профиле.")
	case errors.Is(err, gcal.ErrReadOnly):
		return problem(http.StatusForbidden, "read_only", "Это чужая встреча: изменить её может только организатор.")
	case errors.Is(err, gcal.ErrNotFound):
		return problem(http.StatusNotFound, "not_found", "Этого события уже нет в календаре.")
	default:
		return problem(http.StatusBadGateway, "google_unavailable", "Google Календарь не отвечает. Попробуйте ещё раз через минуту.")
	}
}

// ─── Предпочтения человека ─────────────────────────────────────────────────

// Chronotype — описание биоритма для модели.
func Chronotype(key string) string {
	switch strings.TrimSpace(strings.ToLower(key)) {
	case "morning":
		return "предпочитает требовательную работу утром (примерно до 12:00), тяжёлые задачи ближе к первой половине дня"
	case "midday":
		return "пик продуктивности днём (примерно 12:00–17:00)"
	case "evening":
		return "пик продуктивности вечером (примерно 17:00–22:00)"
	case "night":
		return "лучше соображает поздно вечером и ночью (после 22:00)"
	case "balanced":
		return "без выраженного пика — можно распределять задачи по дню равномерно с учётом занятых слотов"
	default:
		return ""
	}
}

func hours(from, to int) planner.Window { return planner.Window{From: from * 60, To: to * 60} }

// prefs — границы дня и окно пиковой концентрации по биоритму и заметке.
func (p Person) prefs() (prefs planner.Prefs, peak planner.Window) {
	prefs, peak = planner.DefaultPrefs(), hours(9, 13)
	switch strings.TrimSpace(strings.ToLower(p.Chronotype)) {
	case "morning":
		prefs.Day, peak = hours(7, 21), hours(8, 12)
	case "midday":
		peak = hours(12, 17)
	case "evening":
		prefs.Day, peak = hours(9, 23), hours(17, 22)
	case "night":
		prefs.Day, peak = hours(11, 24), hours(20, 24)
	}
	rules := quickadd.ParseRules(p.Note)
	for _, l := range rules.Limits {
		prefs.Limits = append(prefs.Limits, planner.Limit{Days: l.Days, NotBefore: l.NotBefore, NotAfter: l.NotAfter})
	}
	for _, b := range rules.Busy {
		prefs.Weekly = append(prefs.Weekly, planner.WeeklyBusy{Days: b.Days, From: b.From, To: b.To})
	}
	return prefs, peak
}

// ─── Запись в календарь ────────────────────────────────────────────────────

// save создаёт события и заполняет Item.Event. Возвращает число неудач и последнюю ошибку.
func (s *Service) save(ctx context.Context, p Person, items []Item, drafts []gcal.Draft) (failed int, last error) {
	for i, r := range s.calendar.InsertAll(ctx, p.Account, drafts) {
		if r.Err != nil {
			log.Printf("assistant: событие не создано: %v", r.Err)
			failed++
			last = r.Err
			continue
		}
		ev := r.Event
		items[i].Event = &ev
	}
	return failed, last
}

func intervals(events []gcal.Event) []planner.Interval {
	out := make([]planner.Interval, 0, len(events))
	for _, ev := range events {
		if !ev.AllDay {
			out = append(out, planner.Interval{Start: ev.Start, End: ev.End, Title: ev.Title})
		}
	}
	return out
}

// place переносит найденный слот в описание дела.
func (it *Item) place(s planner.Slot, loc *time.Location) {
	start, end := s.Start.In(loc), s.End.In(loc)
	it.Date = start.Format(time.DateOnly)
	if !s.AllDay {
		it.Time, it.EndTime = start.Format("15:04"), end.Format("15:04")
	}
	it.Picked, it.Moved, it.Clash = s.Picked, s.Moved, s.Clash
}

// Цвета Google: срочное — красное, быт — голубой, остальное — по важности.
const (
	colorHome   = "1"
	colorBreak  = "3"
	colorNormal = "5"
	colorLow    = "9"
	colorHigh   = "11"
)
