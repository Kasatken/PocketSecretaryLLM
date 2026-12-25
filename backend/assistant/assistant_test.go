package assistant

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"pocketsecret/gcal"
	"pocketsecret/llm"
	"pocketsecret/planner"
	"pocketsecret/quickadd"
)

var (
	msk = time.FixedZone("MSK", 3*60*60)
	// Пятница, 25 декабря 2026, 12:00.
	noon = time.Date(2026, 12, 25, 12, 0, 0, 0, msk)
)

type fakeCalendar struct {
	events  []gcal.Event
	lists   int
	last    time.Time // до какого момента спрашивали занятость
	created []gcal.Draft
	fail    map[string]error // по названию
	listErr error
}

func (c *fakeCalendar) List(_ context.Context, _ gcal.Account, from, to time.Time) ([]gcal.Event, error) {
	c.lists++
	c.last = to
	var out []gcal.Event
	for _, e := range c.events {
		if e.Start.Before(to) && e.End.After(from) {
			out = append(out, e)
		}
	}
	return out, c.listErr
}

func (c *fakeCalendar) InsertAll(_ context.Context, _ gcal.Account, drafts []gcal.Draft) []gcal.Created {
	out := make([]gcal.Created, len(drafts))
	for i, d := range drafts {
		if err := c.fail[d.Title]; err != nil {
			out[i].Err = err
			continue
		}
		c.created = append(c.created, d)
		out[i].Event = gcal.Event{ID: fmt.Sprintf("ev%d", len(c.created)), Title: d.Title, Start: d.Start, End: d.End}
	}
	return out
}

type fakeModel struct {
	answers []string
	asked   []llm.Request
	err     error
}

func (m *fakeModel) Chat(_ context.Context, r llm.Request) (string, error) {
	m.asked = append(m.asked, r)
	if m.err != nil {
		return "", m.err
	}
	return m.answers[min(len(m.asked), len(m.answers))-1], nil
}

type fakeQuota struct{ used int }

func (q *fakeQuota) CountForDay(context.Context, int64, time.Time) (int, error) { return q.used, nil }
func (q *fakeQuota) TryIncrementCapped(_ context.Context, _ int64, _ time.Time, delta, limit int) (int, bool, error) {
	if q.used+delta > limit {
		return q.used, false, nil
	}
	q.used += delta
	return q.used, true, nil
}
func (q *fakeQuota) Decrement(_ context.Context, _ int64, _ time.Time, delta int) error {
	q.used -= delta
	return nil
}

func setup(cal *fakeCalendar, model *fakeModel, quota *fakeQuota) (*Service, Person) {
	s := New(cal, model, quota, "test", 0)
	s.now = func() time.Time { return noon }
	return s, Person{Account: gcal.Account{UserID: 1}, Location: msk, TimeZone: "Europe/Moscow", Limit: 5}
}

func event(title string, day, fromH, toH int) gcal.Event {
	return gcal.Event{ID: title, Title: title,
		Start: time.Date(2026, 12, day, fromH, 0, 0, 0, msk), End: time.Date(2026, 12, day, toH, 0, 0, 0, msk)}
}

func lines(items []Item) string {
	var out []string
	for _, it := range items {
		out = append(out, strings.TrimSpace(fmt.Sprintf("%s %s %s–%s", it.Title, it.Date[5:], it.Time, it.EndTime)))
	}
	return strings.Join(out, "; ")
}

func stages() (func(Stage), *[]Stage) {
	var seen []Stage
	return func(s Stage) { seen = append(seen, s) }, &seen
}

// ─── Быстрый путь ──────────────────────────────────────────────────────────

func TestAddWithExactTimeSkipsCalendarRead(t *testing.T) {
	cal, model, quota := &fakeCalendar{}, &fakeModel{}, &fakeQuota{}
	s, p := setup(cal, model, quota)
	res := quickadd.Parse("завтра в 15:00 созвон с Аней на 30 минут, в 17 спортзал", noon)
	out, err := s.Add(context.Background(), p, Entries(res.Tasks))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := lines(out.Items), "Созвон с Аней 12-26 15:00–15:30; Спортзал 12-26 17:00–18:00"; got != want {
		t.Errorf("\n  получено  %s\n  ожидалось %s", got, want)
	}
	if cal.lists != 0 || len(model.asked) != 0 || quota.used != 0 {
		t.Errorf("быстрый путь не должен читать календарь (%d), звать модель (%d) и тратить лимит (%d)", cal.lists, len(model.asked), quota.used)
	}
	if len(out.Events()) != 2 {
		t.Errorf("клиенту нужны созданные события, получено %d", len(out.Events()))
	}
}

func TestAddPicksFreeSlot(t *testing.T) {
	cal := &fakeCalendar{events: []gcal.Event{event("Йога", 25, 18, 19), {Title: "Праздник", AllDay: true}}}
	s, p := setup(cal, &fakeModel{}, &fakeQuota{})
	res := quickadd.Parse("вечером почитать", noon)
	out, err := s.Add(context.Background(), p, Entries(res.Tasks))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := lines(out.Items), "Почитать 12-25 19:15–19:45"; got != want || !out.Items[0].Picked {
		t.Errorf("получено %s (picked=%v), ожидалось %s", got, out.Items[0].Picked, want)
	}
}

func TestAddRespectsNote(t *testing.T) {
	s, p := setup(&fakeCalendar{}, &fakeModel{}, &fakeQuota{})
	p.Note = "Не ставь созвоны раньше 11:00"
	res := quickadd.Parse("завтра утром созвон с Петей", noon)
	out, err := s.Add(context.Background(), p, Entries(res.Tasks))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := lines(out.Items), "Созвон с Петей 12-26 11:00–11:30"; got != want {
		t.Errorf("получено %s, ожидалось %s", got, want)
	}
}

func TestAddReportsPartialAndFullFailure(t *testing.T) {
	cal := &fakeCalendar{fail: map[string]error{"Банк": gcal.ErrUnavailable}}
	s, p := setup(cal, &fakeModel{}, &fakeQuota{})
	out, err := s.Add(context.Background(), p, Entries(quickadd.Parse("завтра в 10 банк, в 12 обед", noon).Tasks))
	if err != nil || out.Failed != 1 || out.Items[0].Event != nil || out.Items[1].Event == nil {
		t.Errorf("частичный сбой: err=%v failed=%d", err, out.Failed)
	}

	cal.fail["Банк"] = gcal.ErrAccess
	_, err = s.Add(context.Background(), p, Entries(quickadd.Parse("завтра в 10 банк", noon).Tasks))
	var pr *Problem
	if !errors.As(err, &pr) || pr.Code != "google_access" {
		t.Errorf("при отозванном доступе ожидалась google_access, получено %v", err)
	}
}

// ─── Путь через модель ─────────────────────────────────────────────────────

const twoTasks = `[
 {"title":"Отчёт","date":"2026-12-26","time":"10:00","end_time":"11:30","duration_minutes":90,"is_fixed_time":false,"priority":"high","kind":"task"},
 {"title":"Встреча","date":"2026-12-26","time":"14:00","duration_minutes":"60","is_fixed_time":true,"priority":"medium","kind":"task"}]`

func TestPlanMovesTasksOffBusySlots(t *testing.T) {
	cal := &fakeCalendar{events: []gcal.Event{event("Планёрка", 26, 10, 11)}}
	model, quota := &fakeModel{answers: []string{twoTasks}}, &fakeQuota{}
	s, p := setup(cal, model, quota)
	progress, seen := stages()
	out, err := s.Plan(context.Background(), p, "завтра отчёт и встреча в 14", progress)
	if err != nil {
		t.Fatal(err)
	}
	// Модель поставила отчёт поверх планёрки — сервер сдвинул его, а названное время встречи не тронул.
	if got, want := lines(out.Items), "Отчёт 12-26 11:00–12:30; Встреча 12-26 14:00–15:00"; got != want {
		t.Errorf("\n  получено  %s\n  ожидалось %s", got, want)
	}
	if !out.Items[0].Moved || quota.used != 2 || out.Used != 2 {
		t.Errorf("moved=%v, лимит %d/%d", out.Items[0].Moved, quota.used, out.Used)
	}
	if fmt.Sprint(*seen) != "[reading thinking saving]" {
		t.Errorf("этапы: %v", *seen)
	}
	prompt := model.asked[0].User
	for _, want := range []string{"2026-12-26: 10:00-11:00 Планёрка", "2026-12-26 суббота (завтра)", "«завтра» = 2026-12-26 (суббота)"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("в запросе к модели нет %q:\n%s", want, prompt)
		}
	}
}

func TestPlanRepairsBrokenReply(t *testing.T) {
	model := &fakeModel{answers: []string{"Конечно! Вот план: отчёт в 10", twoTasks}}
	s, p := setup(&fakeCalendar{}, model, &fakeQuota{})
	progress, _ := stages()
	if out, err := s.Plan(context.Background(), p, "спланируй", progress); err != nil || len(out.Items) != 2 || len(model.asked) != 2 {
		t.Errorf("починка: err=%v дел=%d запросов=%d", err, len(out.Items), len(model.asked))
	}
}

func TestPlanQuota(t *testing.T) {
	model := &fakeModel{answers: []string{twoTasks}}
	progress, _ := stages()

	s, p := setup(&fakeCalendar{}, model, &fakeQuota{used: 5})
	_, err := s.Plan(context.Background(), p, "спланируй", progress)
	var pr *Problem
	if !errors.As(err, &pr) || pr.Code != "daily_limit" || len(model.asked) != 0 {
		t.Errorf("при исчерпанном лимите модель звать нельзя: %v, запросов %d", err, len(model.asked))
	}

	quota := &fakeQuota{used: 4}
	s, p = setup(&fakeCalendar{}, model, quota)
	out, err := s.Plan(context.Background(), p, "спланируй", progress)
	if err != nil || len(out.Skipped) != 1 || len(out.Items) != 1 || quota.used != 5 {
		t.Errorf("обрезка по лимиту: err=%v не вошли=%q дел=%d лимит=%d", err, out.Skipped, len(out.Items), quota.used)
	}

	quota = &fakeQuota{}
	s, p = setup(&fakeCalendar{fail: map[string]error{"Отчёт": gcal.ErrUnavailable, "Встреча": gcal.ErrUnavailable}}, model, quota)
	if _, err = s.Plan(context.Background(), p, "спланируй", progress); err == nil || quota.used != 0 {
		t.Errorf("за незаписанные дела лимит надо вернуть: err=%v лимит=%d", err, quota.used)
	}
}

// Модель поставила дело за пределами прочитанной недели: занятость того дня надо дочитать.
func TestPlanChecksFarDays(t *testing.T) {
	far := gcal.Event{ID: "x", Title: "Защита", Start: time.Date(2027, 1, 12, 10, 0, 0, 0, msk), End: time.Date(2027, 1, 12, 13, 0, 0, 0, msk)}
	model := &fakeModel{answers: []string{`[{"title":"Отчёт","date":"2027-01-12","time":"10:00","duration_minutes":60,"kind":"task"}]`}}
	progress, _ := stages()
	cal := &fakeCalendar{events: []gcal.Event{far}}
	s, p := setup(cal, model, &fakeQuota{})
	out, err := s.Plan(context.Background(), p, "спланируй", progress)
	if err != nil {
		t.Fatal(err)
	}
	if cal.lists != 2 || out.Items[0].Time == "10:00" || !out.Items[0].Moved {
		t.Errorf("дело легло поверх занятого через две недели: %s, чтений %d", lines(out.Items), cal.lists)
	}

	// Календарь не прочитался — дела создаём, но человек должен узнать, что накладки никто не проверял.
	s, p = setup(&fakeCalendar{listErr: gcal.ErrUnavailable}, model, &fakeQuota{})
	if out, err := s.Plan(context.Background(), p, "спланируй", progress); err != nil || !out.Unchecked {
		t.Errorf("нет предупреждения о непрочитанной занятости: %v %+v", err, out)
	}
}

// Ответ оборвался на пределе токенов: лучше попросить разбить сообщение, чем молча потерять хвост.
func TestPlanCutReply(t *testing.T) {
	model := &fakeModel{err: llm.ErrCut}
	cal := &fakeCalendar{}
	s, p := setup(cal, model, &fakeQuota{})
	progress, _ := stages()
	_, err := s.Plan(context.Background(), p, "спланируй", progress)
	var pr *Problem
	if !errors.As(err, &pr) || !strings.Contains(pr.Message, "Разбейте") || len(cal.created) != 0 {
		t.Errorf("обрыв ответа: %v, создано %d", err, len(cal.created))
	}
}

func TestAddKeysMakeEventsRepeatable(t *testing.T) {
	cal := &fakeCalendar{}
	s, p := setup(cal, &fakeModel{}, &fakeQuota{})
	entry := Entry{Task: quickadd.Parse("завтра в 15:00 созвон", noon).Tasks[0], Key: "request:1:abc:0"}
	if _, err := s.Add(context.Background(), p, []Entry{entry}); err != nil || cal.created[0].Key != entry.Key {
		t.Errorf("ключ события потерялся по дороге: %v %+v", err, cal.created)
	}
}

func TestPlanHidesProviderErrors(t *testing.T) {
	model := &fakeModel{err: fmt.Errorf("%w: 402 {\"key\":\"sk-or-secret\"}", llm.ErrRejected)}
	s, p := setup(&fakeCalendar{}, model, &fakeQuota{})
	progress, _ := stages()
	_, err := s.Plan(context.Background(), p, "спланируй", progress)
	var pr *Problem
	if !errors.As(err, &pr) || strings.Contains(pr.Message, "sk-or") || strings.Contains(pr.Message, "402") {
		t.Errorf("сообщение для человека: %v", err)
	}
}

// ─── Разбор и нормализация ответа ──────────────────────────────────────────

func TestParseReply(t *testing.T) {
	valid := `[{"title":"Отчёт","date":"2031-01-02","time":"10:00","duration_minutes":60,"kind":"task"}]`
	cases := []struct {
		name, in string
		wantN    int
		wantErr  bool
	}{
		{"чистый массив", valid, 1, false},
		{"массив с пробелами и BOM", "\uFEFF  " + valid + "  ", 1, false},
		{"markdown с языком", "```json\n" + valid + "\n```", 1, false},
		{"текст до блока кода", "Вот план на день:\n```json\n" + valid + "\n```", 1, false},
		{"текст вокруг массива", "Конечно! " + valid + " Удачи!", 1, false},
		{"один объект", `{"title":"Звонок","date":"2031-01-02","time":"12:00"}`, 1, false},
		{"числа строками", `[{"title":"Звонок","date":"2031-01-02","duration_minutes":"45","is_fixed_time":"true"}]`, 1, false},
		{"два объекта", `[{"title":"А","date":"2031-01-02","time":"09:00"},{"title":"Б","date":"2031-01-02","time":"11:00"}]`, 2, false},
		{"лишняя запятая в конце", `[{"title":"А","date":"2031-01-02"},{"title":"Б","date":"2031-01-02"},]`, 2, false},
		{"дел нет", "[]", 0, false},
		// Раньше из обломка списка доставалось первое дело, а остальные пропадали молча.
		{"список оборвался", `[{"title":"А","date":"2031-01-02"},{"title":"Б","da`, 0, true},
		{"кавычка внутри названия", `[{"title":"А","date":"2031-01-02"},{"title":"Кино "Дюна"","date":"2031-01-02"}]`, 0, true},
		{"без JSON", "извините, не могу распланировать", 0, true},
		{"пусто", "", 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tasks, err := parseReply(c.in)
			if (err != nil) != c.wantErr || len(tasks) != c.wantN {
				t.Errorf("дел %d, ошибка %v; ожидалось %d, ошибка: %v", len(tasks), err, c.wantN, c.wantErr)
			}
		})
	}
}

func TestNormalize(t *testing.T) {
	cases := []struct {
		name string
		in   modelTask
		want string // дата время минуты название
	}{
		{"прошедшая дата — сегодня", modelTask{Title: "X", Date: "2026-12-20", Time: "10:00"}, "2026-12-25 10:00 60 X"},
		{"«завтра» словом", modelTask{Title: "X", Date: "завтра", Time: "9:05"}, "2026-12-26 09:05 60 X"},
		{"несуществующая дата", modelTask{Title: "X", Date: "2027-02-30", Time: "10:00"}, "2026-12-25 10:00 60 X"},
		{"битое время — подберёт планировщик", modelTask{Title: "X", Date: "2026-12-28", Time: "25:99"}, "2026-12-28  60 X"},
		{"конец важнее длительности", modelTask{Title: "X", Date: "2026-12-28", Time: "10:00", EndTime: "10:45", DurationMinutes: 90}, "2026-12-28 10:00 45 X"},
		{"конец раньше начала — игнорируем", modelTask{Title: "X", Date: "2026-12-28", Time: "10:00", EndTime: "09:00", DurationMinutes: 30}, "2026-12-28 10:00 30 X"},
		{"ночная смена", modelTask{Title: "X", Date: "2026-12-28", Time: "22:00", EndTime: "06:00"}, "2026-12-28 22:00 480 X"},
		{"длинный день, если конец назван", modelTask{Title: "X", Date: "2026-12-28", Time: "08:00", EndTime: "23:00"}, "2026-12-28 08:00 900 X"},
		{"слишком короткое дело", modelTask{Title: "X", Date: "2026-12-28", Time: "10:00", DurationMinutes: 5}, "2026-12-28 10:00 15 X"},
		{"перерыв по умолчанию", modelTask{Kind: "BREAK", Date: "2026-12-28", Time: "13:00"}, "2026-12-28 13:00 10 Перерыв"},
		{"длинный перерыв", modelTask{Kind: "break", Title: "Чай", Date: "2026-12-28", Time: "13:00", DurationMinutes: 45}, "2026-12-28 13:00 20 Чай"},
		{"без названия — из текста", modelTask{Date: "2026-12-28", Time: "13:00"}, "2026-12-28 13:00 30 позаниматься спортом"},
		{"длинное название режем по буквам", modelTask{Title: strings.Repeat("ю", 70), Date: "2026-12-28", Time: "13:00"}, "2026-12-28 13:00 60 " + strings.Repeat("ю", 60)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := normalize(c.in, "позаниматься спортом", noon)
			if s := fmt.Sprintf("%s %s %d %s", got.Date, got.Time, got.DurationMinutes, got.Title); s != c.want {
				t.Errorf("\n  получено  %s\n  ожидалось %s", s, c.want)
			}
		})
	}
}

func TestCaps(t *testing.T) {
	tasks := []modelTask{
		{Title: "A", Date: "2026-12-26", Time: "09:00", Kind: "task"},
		{Title: "Чай", Date: "2026-12-26", Time: "10:00", Kind: "break"},
		{Title: "Глаза", Date: "2026-12-26", Time: "11:00", Kind: "break"},
		{Title: "Лишний", Date: "2026-12-26", Time: "12:00", Kind: "break"},
		{Title: "B", Date: "2026-12-26", Time: "13:00", Kind: "task"},
		{Title: "Другой день", Date: "2026-12-27", Time: "10:00", Kind: "break"},
	}
	if got := capBreaks(tasks, 2); len(got) != 5 {
		t.Errorf("перерывов должно остаться два в день: %d дел", len(got))
	}
	kept, skipped := capToQuota(tasks, 1)
	if len(kept) != 5 || kept[0].Title != "A" || len(skipped) != 1 || skipped[0] != "B" {
		t.Errorf("лимит ограничивает дела, а не перерывы: %d, не вошли %q", len(kept), skipped)
	}
}

func TestColors(t *testing.T) {
	cases := []struct {
		task modelTask
		want string
	}{
		{modelTask{Kind: "break", Priority: "high"}, colorBreak},
		{modelTask{Priority: "high", Context: "home"}, colorHigh},
		{modelTask{Priority: "medium", Context: "home"}, colorHome},
		{modelTask{Priority: "low", Title: "Купить продукты по списку"}, colorHome},
		{modelTask{Priority: "low", Title: "Созвон"}, colorLow},
		{modelTask{Priority: "medium", Title: "Созвон"}, colorNormal},
	}
	for _, c := range cases {
		if got := c.task.color(); got != c.want {
			t.Errorf("%+v: цвет %s, ожидался %s", c.task, got, c.want)
		}
	}
}

// Пакеты договорились об одном значении «время не названо».
func TestNoTimeIsShared(t *testing.T) {
	if quickadd.NoTime != planner.NoTime {
		t.Fatal("quickadd.NoTime и planner.NoTime разошлись")
	}
}
