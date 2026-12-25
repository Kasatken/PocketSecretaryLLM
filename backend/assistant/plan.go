package assistant

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"pocketsecret/gcal"
	"pocketsecret/llm"
	"pocketsecret/planner"
	"pocketsecret/quickadd"
)

// Stage — на каком шаге находится планирование. Клиент показывает его вместо безликого «загрузка».
type Stage string

// Шаги пути через модель.
const (
	StageReading  Stage = "reading"  // смотрим календарь
	StageThinking Stage = "thinking" // модель раскладывает дела
	StageSaving   Stage = "saving"   // записываем события
)

// maxBreaksPerDay — больше двух перерывов в день модель предлагать не должна, но иногда предлагает.
const maxBreaksPerDay = 2

// Plan раскладывает сообщение с помощью модели. Долгая операция: вызывается из фоновой задачи.
func (s *Service) Plan(ctx context.Context, p Person, text string, progress func(Stage)) (Outcome, error) {
	out := Outcome{Source: SourceAI}
	now := s.Now(p)
	today := QuotaDay(s.now())
	used, err := s.quota.CountForDay(ctx, p.Account.UserID, today)
	if err != nil {
		return out, err
	}
	if used >= p.Limit {
		return out, limitProblem(p.Limit)
	}

	progress(StageReading)
	// Без занятости планировать можно, просто хуже: сбой чтения не повод отказывать.
	horizon := startOfDay(now).AddDate(0, 0, planDays)
	events, err := s.calendar.List(ctx, p.Account, startOfDay(now), horizon)
	if err != nil {
		if pr := CalendarProblem(err); pr.Code == "google_access" {
			return out, pr
		}
		log.Printf("assistant: занятость не прочитана: %v", err)
		out.Unchecked = true
	}

	progress(StageThinking)
	started := time.Now()
	tasks, err := s.ask(ctx, userPrompt(p, text, now, events))
	log.Printf("assistant: модель %s ответила за %d мс", s.modelName, time.Since(started).Milliseconds())
	if err != nil {
		return out, problem(http.StatusBadGateway, "ai_failed", llm.UserMessage(err))
	}
	for i := range tasks {
		tasks[i] = normalize(tasks[i], text, now)
	}
	tasks = capBreaks(tasks, maxBreaksPerDay)
	tasks, out.Skipped = capToQuota(tasks, p.Limit-used)
	sortByStart(tasks)

	// Модель могла поставить дело дальше той недели, занятость которой мы прочитали.
	if last := lastDay(tasks, now); !last.Before(horizon) {
		later, err := s.calendar.List(ctx, p.Account, horizon, last.AddDate(0, 0, 1))
		if err != nil {
			log.Printf("assistant: дальняя занятость не прочитана: %v", err)
			out.Unchecked = true
		}
		events = append(events, later...)
	}

	prefs, _ := p.prefs()
	items := make([]planner.Item, len(tasks))
	for i := range tasks {
		items[i] = tasks[i].item(now)
	}
	slots := planner.Place(now, items, intervals(events), prefs)

	var drafts []gcal.Draft
	for i := range tasks {
		if slots[i].Dropped {
			continue // перерыву не нашлось места
		}
		t := &tasks[i]
		it := Item{Title: t.Title, Kind: t.Kind, Priority: t.Priority, Reason: t.Reasoning, Subtasks: t.Subtasks}
		it.place(slots[i], p.Location)
		out.Items = append(out.Items, it)
		drafts = append(drafts, gcal.Draft{
			Title: t.Title, Description: t.description(), ColorID: t.color(), Break: t.isBreak(),
			Start: slots[i].Start, End: slots[i].End, TimeZone: p.TimeZone,
		})
	}

	if len(out.Items) == 0 {
		return out, problem(http.StatusUnprocessableEntity, "nothing", "Не нашёл в сообщении дел. Напишите, что и когда нужно сделать.")
	}

	// Лимит списываем до записи одним атомарным запросом, чтобы параллельные сообщения его не обошли,
	// а за незаписавшиеся дела возвращаем.
	delta := countTasks(out.Items)
	total, ok, err := s.quota.TryIncrementCapped(ctx, p.Account.UserID, today, delta, p.Limit)
	if err != nil {
		return out, err
	}
	if !ok {
		return out, limitProblem(p.Limit)
	}
	out.Used = total

	progress(StageSaving)
	failed, saveErr := s.save(ctx, p, out.Items, drafts)
	out.Failed = failed
	if failed > 0 {
		refund := 0
		for _, it := range out.Items {
			if it.Event == nil && it.Kind != "break" {
				refund++
			}
		}
		// Контекст мог истечь на записи событий, а лимит вернуть всё равно надо.
		if err := s.quota.Decrement(context.WithoutCancel(ctx), p.Account.UserID, today, refund); err != nil {
			log.Printf("assistant: лимит не возвращён: %v", err)
		} else {
			out.Used -= refund
		}
	}
	if failed == len(out.Items) {
		return out, CalendarProblem(saveErr)
	}
	return out, nil
}

// ask спрашивает модель и, если ответ не разобрался, один раз просит починить JSON.
func (s *Service) ask(ctx context.Context, prompt string) ([]modelTask, error) {
	answer, err := s.model.Chat(ctx, llm.Request{
		Model: s.modelName, System: systemPrompt, User: prompt, MaxTokens: s.maxTokens, Temperature: 0.3, Attempts: 2,
	})
	if err != nil {
		return nil, err
	}
	tasks, parseErr := parseReply(answer)
	if parseErr == nil {
		return tasks, nil
	}
	log.Printf("assistant: ответ модели не разобран (%v), прошу починить: %.300q", parseErr, answer)
	fixed, err := s.model.Chat(ctx, llm.Request{
		Model: s.modelName, System: repairPrompt, User: repairInput(answer), MaxTokens: min(s.maxTokens, 4096), Temperature: 0.05,
	})
	if err != nil {
		return nil, err
	}
	return parseReply(fixed)
}

// QuotaDay — сутки лимита считаются по UTC.
func QuotaDay(now time.Time) time.Time {
	y, m, d := now.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// UsedToday — сколько дел через модель человек уже создал за эти сутки.
func (s *Service) UsedToday(ctx context.Context, userID int64) (int, error) {
	return s.quota.CountForDay(ctx, userID, QuotaDay(s.now()))
}

// LimitMessage объясняет исчерпанный лимит и подсказывает, что делать дальше.
func LimitMessage(limit int) string {
	return fmt.Sprintf("Лимит ИИ на сегодня исчерпан (%d). Дела с днём и временем можно добавлять без ограничений.", limit)
}

func limitProblem(limit int) *Problem {
	return problem(http.StatusForbidden, "daily_limit", LimitMessage(limit))
}

// ─── Нормализация ответа модели ────────────────────────────────────────────

var (
	isoDate  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	clockHHM = regexp.MustCompile(`^(\d{1,2}):(\d{2})$`)
)

// normalize приводит дело к надёжному виду: у него всегда есть название, дата не в прошлом и длительность.
func normalize(t modelTask, userText string, now time.Time) modelTask {
	if t.isBreak() {
		t.Kind = "break"
	} else {
		t.Kind = "task"
	}

	t.Title = strings.TrimSpace(t.Title)
	if t.Title == "" {
		t.Title = "Перерыв"
		if !t.isBreak() {
			t.Title = firstWords(userText)
		}
	}
	if rs := []rune(t.Title); len(rs) > 60 {
		t.Title = strings.TrimSpace(string(rs[:60]))
	}

	today := now.Format(time.DateOnly)
	date := strings.ToLower(strings.TrimSpace(t.Date))
	switch {
	case isoDate.MatchString(date) && date >= today && validDate(date):
		t.Date = date
	case strings.Contains(date, "послезавтра"):
		t.Date = now.AddDate(0, 0, 2).Format(time.DateOnly)
	case strings.Contains(date, "завтра"), date == "tomorrow":
		t.Date = now.AddDate(0, 0, 1).Format(time.DateOnly)
	default:
		t.Date = today
	}

	start := parseClock(t.Time)
	end := parseClock(t.EndTime)
	if start == planner.NoTime {
		t.Time, t.IsFixedTime = "", 0
	} else {
		t.Time = clockText(start)
	}
	minutes := int(t.DurationMinutes)
	if start >= 17*60 && end != planner.NoTime && end <= 12*60 {
		end += 24 * 60 // «с 22:00 до 06:00» — смена через полночь
	}
	named := start != planner.NoTime && end > start
	if named {
		minutes = end - start
	}
	if t.isBreak() {
		if minutes <= 0 {
			minutes = 10
		}
		minutes = min(max(minutes, 5), 20)
		t.Subtasks = nil
	} else {
		if minutes <= 0 {
			minutes = quickadd.Guess(t.Title).Minutes
		}
		longest := 12 * 60 // дольше модель не планирует, если конец не назвали прямо
		if named {
			longest = 24 * 60
		}
		minutes = min(max(minutes, 15), longest)
	}
	t.DurationMinutes = looseInt(minutes)

	switch p := strings.ToLower(strings.TrimSpace(t.Priority)); p {
	case "high", "medium", "low":
		t.Priority = p
	default:
		t.Priority = "medium"
	}
	t.Reasoning = strings.TrimSpace(t.Reasoning)
	return t
}

// item — дело модели на языке планировщика. Названное человеком время не двигаем, остальное обходит занятое.
func (t *modelTask) item(now time.Time) planner.Item {
	day, _ := time.ParseInLocation(time.DateOnly, t.Date, now.Location())
	start := parseClock(t.Time)
	it := planner.Item{
		Day: day, Start: start, NotBefore: planner.NoTime, NotAfter: planner.NoTime,
		Duration: time.Duration(t.DurationMinutes) * time.Minute, Break: t.isBreak(),
	}
	past := start != planner.NoTime && day.Add(time.Duration(start)*time.Minute).Before(now)
	it.Fixed = t.IsFixedTime != 0 && start != planner.NoTime && !past
	return it
}

func (t *modelTask) description() string {
	var parts []string
	if t.Reasoning != "" {
		parts = append(parts, t.Reasoning)
	}
	var steps []string
	for _, st := range t.Subtasks {
		if st = strings.TrimSpace(st); st != "" {
			steps = append(steps, fmt.Sprintf("%d) %s", len(steps)+1, st))
		}
	}
	if len(steps) > 0 {
		parts = append(parts, "Подзадачи: "+strings.Join(steps, "; "))
	}
	return strings.Join(parts, "\n\n")
}

func (t *modelTask) color() string {
	switch {
	case t.isBreak():
		return colorBreak
	case t.Priority == "high":
		return colorHigh
	case strings.EqualFold(strings.TrimSpace(t.Context), "home"), quickadd.Guess(t.Title).Home:
		return colorHome
	case t.Priority == "low":
		return colorLow
	}
	return colorNormal
}

func capBreaks(tasks []modelTask, perDay int) []modelTask {
	seen := map[string]int{}
	out := tasks[:0:0]
	for _, t := range tasks {
		if t.isBreak() {
			if seen[t.Date] >= perDay {
				continue
			}
			seen[t.Date]++
		}
		out = append(out, t)
	}
	return out
}

// capToQuota оставляет столько дел, сколько позволяет лимит, и возвращает названия остальных.
// Перерывы в лимит не входят.
func capToQuota(tasks []modelTask, limit int) (kept []modelTask, skipped []string) {
	n := 0
	for _, t := range tasks {
		if !t.isBreak() {
			if n >= limit {
				skipped = append(skipped, t.Title)
				continue
			}
			n++
		}
		kept = append(kept, t)
	}
	return kept, skipped
}

// lastDay — самый поздний день среди дел.
func lastDay(tasks []modelTask, now time.Time) time.Time {
	last := startOfDay(now)
	for _, t := range tasks {
		if d, err := time.ParseInLocation(time.DateOnly, t.Date, now.Location()); err == nil && d.After(last) {
			last = d
		}
	}
	return last
}

func sortByStart(tasks []modelTask) {
	sort.SliceStable(tasks, func(i, j int) bool {
		if tasks[i].Date != tasks[j].Date {
			return tasks[i].Date < tasks[j].Date
		}
		return tasks[i].Time < tasks[j].Time
	})
}

func countTasks(items []Item) int {
	n := 0
	for _, it := range items {
		if it.Kind != "break" {
			n++
		}
	}
	return n
}

func parseClock(s string) int {
	m := clockHHM.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return planner.NoTime
	}
	h, _ := strconv.Atoi(m[1])
	mi, _ := strconv.Atoi(m[2])
	if h > 23 || mi > 59 {
		return planner.NoTime
	}
	return h*60 + mi
}

func clockText(minute int) string { return fmt.Sprintf("%02d:%02d", minute/60, minute%60) }

func validDate(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func firstWords(text string) string {
	words := strings.Fields(text)
	if len(words) == 0 {
		return "Дело"
	}
	return strings.Trim(strings.Join(words[:min(len(words), 6)], " "), " ,.;:")
}
