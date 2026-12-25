package planner

import (
	"testing"
	"time"
)

var (
	msk = time.FixedZone("MSK", 3*60*60)
	// Пятница, 25 декабря 2026, 12:07 — некруглое время, чтобы проверить округление.
	now = time.Date(2026, 12, 25, 12, 7, 0, 0, msk)
)

func day(offset int) time.Time { return time.Date(2026, 12, 25+offset, 0, 0, 0, 0, msk) }

func busy(offset, fromH, fromM, toH, toM int, title string) Interval {
	return Interval{
		Start: time.Date(2026, 12, 25+offset, fromH, fromM, 0, 0, msk),
		End:   time.Date(2026, 12, 25+offset, toH, toM, 0, 0, msk),
		Title: title,
	}
}

func item(mod func(*Item)) Item {
	it := Item{Start: NoTime, NotBefore: NoTime, NotAfter: NoTime, Duration: time.Hour}
	if mod != nil {
		mod(&it)
	}
	return it
}

func span(s Slot) string {
	if s.Dropped {
		return "пропущено"
	}
	return s.Start.Format("01-02 15:04") + "–" + s.End.Format("15:04")
}

func TestPlace(t *testing.T) {
	evening := Window{From: 18 * 60, To: 22 * 60}
	cases := []struct {
		name  string
		items []Item
		busy  []Interval
		prefs func(*Prefs)
		want  []string
	}{
		{"без условий — ближайшая четверть часа с запасом", []Item{item(nil)}, nil, nil, []string{"12-25 12:30–13:30"}},
		{"обходит занятое с буфером 10 минут", []Item{item(nil)},
			[]Interval{busy(0, 12, 0, 13, 0, "Обед"), busy(0, 14, 0, 15, 0, "Созвон")}, nil, []string{"12-25 15:15–16:15"}},
		{"названное время не двигаем", []Item{item(func(i *Item) { i.Day, i.Start, i.Fixed = day(1), 10*60, true })},
			[]Interval{busy(1, 10, 0, 11, 0, "Планёрка")}, nil, []string{"12-26 10:00–11:00"}},
		{"гибкое дело обходит закреплённое, даже если оно в списке позже", []Item{
			item(func(i *Item) { i.Day = day(1) }),
			item(func(i *Item) { i.Day, i.Start, i.Fixed = day(1), 8*60, true }),
		}, nil, nil, []string{"12-26 09:15–10:15", "12-26 08:00–09:00"}},
		{"вечером — только вечером", []Item{item(func(i *Item) { i.Day, i.Window = day(0), evening })},
			[]Interval{busy(0, 18, 0, 19, 0, "Йога")}, nil, []string{"12-25 19:15–20:15"}},
		{"потом — после предыдущего", []Item{
			item(func(i *Item) { i.Day, i.Start, i.Fixed = day(1), 14*60, true }),
			item(func(i *Item) { i.AfterPrev = true }),
		}, nil, nil, []string{"12-26 14:00–15:00", "12-26 15:15–16:15"}},
		{"до 18:00 — успевает закончить", []Item{item(func(i *Item) { i.Day, i.NotAfter = day(0), 18*60 })},
			[]Interval{busy(0, 12, 0, 16, 45, "Воркшоп")}, nil, []string{"12-25 17:00–18:00"}},
		{"после 18:00", []Item{item(func(i *Item) { i.Day, i.NotBefore = day(1), 18*60 })}, nil, nil, []string{"12-26 18:00–19:00"}},
		{"к 8 утра — делаем накануне", []Item{item(func(i *Item) { i.Day, i.NotAfter, i.Eve = day(1), 8*60, true })}, nil, nil, []string{"12-25 12:30–13:30"}},
		{"к 8 утра, а накануне всё занято — успеваем утром", []Item{item(func(i *Item) { i.Day, i.NotAfter, i.Eve = day(1), 8*60, true })},
			[]Interval{busy(0, 12, 0, 23, 59, "Смена")}, nil, []string{"12-26 07:00–08:00"}},
		{"день забит — переносим на следующий, если день не назван", []Item{item(nil)},
			[]Interval{busy(0, 12, 0, 23, 59, "Смена")}, nil, []string{"12-26 08:00–09:00"}},
		{"предпочтительное окно важнее раннего", []Item{item(func(i *Item) { i.Prefer = []Window{{From: 17 * 60, To: 21 * 60}} })}, nil, nil, []string{"12-25 17:00–18:00"}},
		{"граница из заметки: не раньше 11", []Item{item(func(i *Item) { i.Day = day(1) })}, nil,
			func(p *Prefs) { p.Limits = []Limit{{NotBefore: 11 * 60, NotAfter: NoTime}} }, []string{"12-26 11:00–12:00"}},
		{"просят «вечером», а в заметке «не позже 18»: просьба важнее, дела друг за другом", []Item{
			item(func(i *Item) { i.Day, i.Window = day(1), evening }),
			item(func(i *Item) { i.Day, i.Window = day(1), evening }),
		}, nil, func(p *Prefs) { p.Limits = []Limit{{NotBefore: NoTime, NotAfter: 18 * 60}} },
			[]string{"12-26 18:00–19:00", "12-26 19:15–20:15"}},
		{"вечер занят целиком — ближайшее свободное, а не поверх", []Item{item(func(i *Item) { i.Day, i.Window = day(1), evening })},
			[]Interval{busy(1, 17, 0, 23, 59, "Свадьба")}, nil, []string{"12-26 16:00–17:00"}},
		{"регулярная занятость из заметки", []Item{item(func(i *Item) { i.Day, i.Window = day(4), evening })}, nil,
			func(p *Prefs) {
				p.Weekly = []WeeklyBusy{{Days: []time.Weekday{time.Tuesday}, From: 18 * 60, To: 19 * 60}}
			}, []string{"12-29 19:15–20:15"}},
		{"модель поставила на занятое — сдвигаем рядом", []Item{item(func(i *Item) { i.Day, i.Start = day(1), 10*60 })},
			[]Interval{busy(1, 10, 0, 11, 0, "Планёрка")}, nil, []string{"12-26 11:00–12:00"}},
		{"перерыву не нашлось места — пропускаем", []Item{item(func(i *Item) { i.Day, i.Start, i.Break, i.Duration = day(1), 12*60, true, 10*time.Minute })},
			[]Interval{busy(1, 9, 0, 18, 0, "Конференция")}, nil, []string{"пропущено"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			prefs := DefaultPrefs()
			if c.prefs != nil {
				c.prefs(&prefs)
			}
			for i, s := range Place(now, c.items, c.busy, prefs) {
				if got := span(s); got != c.want[i] {
					t.Errorf("дело %d: %s, ожидалось %s", i, got, c.want[i])
				}
			}
		})
	}
}

func TestPlaceReportsClash(t *testing.T) {
	got := Place(now, []Item{item(func(i *Item) { i.Day, i.Start, i.Fixed = day(1), 10*60, true })},
		[]Interval{busy(1, 10, 30, 11, 0, "Планёрка")}, DefaultPrefs())
	if got[0].Clash != "Планёрка" {
		t.Errorf("о пересечении надо сообщить, получено %q", got[0].Clash)
	}
}

// Что бы ни было в календаре, подобранные слоты не пересекаются ни с ним, ни между собой и не уходят в прошлое.
func TestPlaceNeverOverlaps(t *testing.T) {
	for seed := 0; seed < 200; seed++ {
		var taken []Interval
		for k := 0; k < 12; k++ {
			h := (seed*7 + k*5) % 15
			d := (seed + k) % 5
			taken = append(taken, busy(d, 8+h, (seed*13+k*15)%60, 8+h+1, (seed*13+k*15)%60, "Занято"))
		}
		var items []Item
		for k := 0; k < 5; k++ {
			items = append(items, item(func(i *Item) { i.Duration = time.Duration(15+(seed+k)%6*15) * time.Minute }))
		}
		slots := Place(now, items, taken, DefaultPrefs())
		for i, s := range slots {
			if s.Start.Before(now) {
				t.Fatalf("seed %d: слот %s в прошлом", seed, span(s))
			}
			for _, b := range taken {
				if s.Start.Before(b.End) && s.End.After(b.Start) {
					t.Fatalf("seed %d: слот %s пересёк занятое %s–%s", seed, span(s), b.Start.Format("01-02 15:04"), b.End.Format("15:04"))
				}
			}
			for j := range slots[:i] {
				if s.Start.Before(slots[j].End) && s.End.After(slots[j].Start) {
					t.Fatalf("seed %d: слоты %s и %s пересеклись", seed, span(slots[j]), span(s))
				}
			}
		}
	}
}
