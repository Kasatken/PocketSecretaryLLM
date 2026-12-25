package quickadd

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// Корпус testdata/corpus.json составлен отдельно от парсера: 180 фраз, как их пишут люди с телефона.
// Он проверяет два свойства: быстрый путь понимает простые фразы и не берётся за сложные.
//
// Первый прогон, до правок по корпусу: простые — верно 133 из 140, сложные — отдано ИИ 33 из 40.
// Сейчас это регрессионный набор: точность на новых фразах ближе к тем числам, а не к 100%.

type corpusTask struct {
	Title    string  `json:"title"`
	Date     *string `json:"date"`
	Time     *string `json:"time"`
	Duration *int    `json:"duration"`
	Deadline *string `json:"deadline"`
	Part     *string `json:"part"`
	AllDay   bool    `json:"all_day"`
	Priority *string `json:"priority"`
}

type corpusCase struct {
	Text  string       `json:"text"`
	Route string       `json:"route"` // fast — справится разбор, ai — нужна модель
	Tasks []corpusTask `json:"tasks"`
}

func loadCorpus(t testing.TB) []corpusCase { return loadCases(t, "testdata/corpus.json") }

func loadCases(t testing.TB, path string) []corpusCase {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cases []corpusCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

// corpusLine приводит ожидаемое и полученное дело к одной строке для сравнения.
func corpusLine(title, date, clock string, duration int, deadline, part string, allDay, high bool) string {
	return fmt.Sprintf("%s · %s · %s · %d · %s · %s · %v · %v",
		normalizeWord(title), date, clock, duration, deadline, part, allDay, high)
}

func (c corpusTask) line() string {
	str := func(p *string) string {
		if p == nil {
			return "-"
		}
		return *p
	}
	d := 0
	if c.Duration != nil {
		d = *c.Duration
	}
	return corpusLine(c.Title, str(c.Date), str(c.Time), d, str(c.Deadline), str(c.Part), c.AllDay, c.Priority != nil)
}

func taskLine(t Task) string {
	date := "-"
	switch {
	case !t.Date.IsZero():
		date = t.Date.Format(time.DateOnly)
	case !t.Due.IsZero():
		date = t.Due.Format(time.DateOnly)
	}
	hm := func(m int) string {
		if m == NoTime {
			return "-"
		}
		return fmt.Sprintf("%02d:%02d", m/60, m%60)
	}
	part := map[Part]string{PartAny: "-", PartMorning: "morning", PartLunch: "day", PartDay: "day",
		PartAfternoon: "day", PartEvening: "evening", PartLate: "evening", PartNight: "night"}[t.Part]
	return corpusLine(t.Title, date, hm(t.Start), t.Duration, hm(t.Deadline), part, t.AllDay, t.High)
}

func TestCorpus(t *testing.T) {
	var fast, right, wrong, passed, ai, aiRight, aiWrong int
	for _, c := range loadCorpus(t) {
		res := Parse(c.Text, testNow)
		if c.Route == "ai" {
			ai++
			if res.Ready {
				aiWrong++
				t.Errorf("ВЗЯТО ЗРЯ %q → %v", c.Text, briefs(res.Tasks))
			} else {
				aiRight++
			}
			continue
		}
		fast++
		var want, got []string
		for _, w := range c.Tasks {
			want = append(want, w.line())
		}
		for _, g := range res.Tasks {
			got = append(got, taskLine(g))
		}
		same := strings.Join(want, "\n") == strings.Join(got, "\n")
		switch {
		case !res.Ready:
			passed++
			t.Errorf("ОТДАНО ИИ ЗРЯ (%s, разбор верный: %v) %q", res.Reason, same, c.Text)
		case same:
			right++
		default:
			wrong++
			t.Errorf("ОШИБКА  %q\n    ждали    %s\n    получили %s", c.Text, strings.Join(want, "\n             "), strings.Join(got, "\n             "))
		}
	}
	t.Logf("простые: %d — верно %d, неверно %d, отдано ИИ %d; сложные: %d — отдано ИИ %d, взято зря %d",
		fast, right, wrong, passed, ai, aiRight, aiWrong)
}

// TestFreshCorpus — вторая независимая проверка: 200 фраз, составленных без знания правил, с опечатками,
// без знаков и с числами-ловушками. При первом прогоне верно разобрались 125 простых из 160.
// Не все расхождения — ошибки: «починить табуретку и смазать замок» мы оставляем одним делом.
// Тест не даёт точности упасть: стало лучше — поднимите порог.
func TestFreshCorpus(t *testing.T) {
	const wantRight, maxSilent, maxTaken = 138, 8, 2
	right, silent, taken := 0, 0, 0
	for _, c := range loadCases(t, "testdata/fresh.json") {
		res := Parse(c.Text, testNow)
		if c.Route == "ai" {
			if res.Ready {
				taken++
				t.Logf("взято без ИИ: %q", c.Text)
			}
			continue
		}
		var want, got []string
		for _, w := range c.Tasks {
			want = append(want, w.line())
		}
		for _, g := range res.Tasks {
			got = append(got, taskLine(g))
		}
		switch {
		case !res.Ready: // спросили человека или ИИ — это не ошибка
		case strings.Join(want, "\n") == strings.Join(got, "\n"):
			right++
		default:
			silent++
			t.Logf("иначе, чем ждали: %q → %v", c.Text, got)
		}
	}
	if right < wantRight || silent > maxSilent || taken > maxTaken {
		t.Errorf("верно %d (нужно ≥ %d), молча иначе %d (≤ %d), взято без ИИ %d (≤ %d)", right, wantRight, silent, maxSilent, taken, maxTaken)
	}
}
