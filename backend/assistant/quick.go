package assistant

import (
	"context"
	"net/http"
	"time"

	"pocketsecret/gcal"
	"pocketsecret/planner"
	"pocketsecret/quickadd"
)

// partWindows — часы для «утром», «после обеда», «вечером».
var partWindows = map[quickadd.Part]planner.Window{
	quickadd.PartMorning:   {From: 8 * 60, To: 12 * 60},
	quickadd.PartLunch:     {From: 12*60 + 30, To: 14*60 + 30},
	quickadd.PartDay:       {From: 12 * 60, To: 17 * 60},
	quickadd.PartAfternoon: {From: 14 * 60, To: 18 * 60},
	quickadd.PartEvening:   {From: 18 * 60, To: 22 * 60},
	quickadd.PartLate:      {From: 21 * 60, To: 23*60 + 30},
	quickadd.PartNight:     {From: 22 * 60, To: 24 * 60},
}

// Entry — дело для быстрого пути: разобранная фраза, поправленная человеком, или стикер из бэклога.
type Entry struct {
	quickadd.Task
	Color string // пусто — подобрать по смыслу
	Note  string // описание события
	Key   string // см. gcal.Draft.Key
}

// Entries заворачивает разобранные дела без правок.
func Entries(tasks []quickadd.Task) []Entry {
	out := make([]Entry, len(tasks))
	for i, t := range tasks {
		out[i].Task = t
	}
	return out
}

// Add создаёт дела быстрым путём: без модели и без расхода лимита.
func (s *Service) Add(ctx context.Context, p Person, tasks []Entry) (Outcome, error) {
	out := Outcome{Source: SourceQuick}
	if len(tasks) == 0 {
		return out, problem(http.StatusBadRequest, "empty", "Напишите, что нужно сделать.")
	}
	if len(tasks) > MaxTasks {
		return out, problem(http.StatusBadRequest, "too_many", "За один раз можно добавить не больше 12 дел.")
	}
	now := s.Now(p)
	prefs, peak := p.prefs()

	items := make([]planner.Item, len(tasks))
	open := false // есть ли дела, которым надо искать место
	last := now
	for i, t := range tasks {
		items[i] = plannerItem(t.Task, peak, now)
		open = open || !(items[i].Fixed || items[i].AllDay)
		for _, d := range []time.Time{items[i].Day, items[i].LastDay} {
			if d.After(last) {
				last = d
			}
		}
	}

	// Если время названо у всех дел, календарь читать незачем: одним обращением к Google меньше.
	var busy []planner.Interval
	if open {
		until := maxTime(now.AddDate(0, 0, planDays), last.AddDate(0, 0, 1))
		events, err := s.calendar.List(ctx, p.Account, now, until)
		if err != nil {
			return out, CalendarProblem(err)
		}
		busy = intervals(events)
	}

	slots := planner.Place(now, items, busy, prefs)
	drafts := make([]gcal.Draft, len(tasks))
	out.Items = make([]Item, len(tasks))
	for i, t := range tasks {
		it := Item{Title: t.Title, Kind: "task", Priority: "medium"}
		color := colorNormal
		switch {
		case t.High:
			it.Priority, color = "high", colorHigh
		case quickadd.Guess(t.Title).Home:
			color = colorHome
		}
		if t.Color != "" {
			color = t.Color
		}
		it.place(slots[i], p.Location)
		out.Items[i] = it
		drafts[i] = gcal.Draft{Title: t.Title, Description: t.Note, ColorID: color, Start: slots[i].Start, End: slots[i].End, AllDay: slots[i].AllDay, TimeZone: p.TimeZone, Key: t.Key}
	}
	failed, err := s.save(ctx, p, out.Items, drafts)
	if failed == len(tasks) {
		return out, CalendarProblem(err)
	}
	out.Failed = failed
	return out, nil
}

// plannerItem переводит разобранное дело на язык планировщика.
func plannerItem(t quickadd.Task, peak planner.Window, now time.Time) planner.Item {
	guess := quickadd.Guess(t.Title)
	minutes := t.Duration
	if minutes <= 0 {
		minutes = guess.Minutes
	}
	it := planner.Item{
		Day:       t.Date,
		LastDay:   t.Due,
		Start:     t.Start,
		Fixed:     t.Start != quickadd.NoTime,
		NotBefore: t.After,
		NotAfter:  t.Deadline,
		Window:    partWindows[t.Part],
		Duration:  time.Duration(minutes) * time.Minute,
		AllDay:    t.AllDay,
		AfterPrev: t.Follows,
		Eve:       guess.Effort == quickadd.EffortDeep,
	}
	if t.SoftDate { // «на следующей неделе» — до воскресенья той недели
		it.LastDay = t.Date.AddDate(0, 0, (7-int(t.Date.Weekday()))%7)
	}
	if it.Fixed && it.Day.IsZero() {
		it.Day = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	}
	switch guess.Effort {
	case quickadd.EffortDeep:
		it.Prefer = []planner.Window{peak, hours(9, 13), hours(14, 18)}
	case quickadd.EffortLight:
		it.Prefer = []planner.Window{hours(17, 21), hours(12, 17)}
	default:
		it.Prefer = []planner.Window{hours(10, 18)}
	}
	return it
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
