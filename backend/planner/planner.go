// Package planner раскладывает дела по свободным окнам календаря.
//
// Чистая логика без сети и базы: на входе дела, занятые интервалы и предпочтения, на выходе — слоты.
// Одинаково работает и для быстрого разбора (время подбираем сами), и для ответа модели
// (проверяем, что она не поставила дело поверх занятого).
package planner

import (
	"sort"
	"time"
)

// NoTime — «граница не задана» для полей в минутах от полуночи.
const NoTime = -1

const (
	dayMinutes = 24 * 60
	// horizonDays — на сколько дней вперёд ищем место, если день не назван.
	horizonDays = 7
	// lead — не ставим дело раньше, чем через столько минут от «сейчас».
	lead = 10 * time.Minute
	// grid — подобранное время кратно четверти часа.
	grid = 15 * time.Minute
	// earliest — раньше семи утра ничего не ставим, если человек сам об этом не попросил.
	earliest = 7 * 60
	// earlyDeadline — срок «к 10 утра» и раньше выполняем накануне.
	earlyDeadline = 10 * 60
)

// Window — окно внутри дня в минутах от полуночи. Нулевое — весь день.
type Window struct{ From, To int }

func (w Window) empty() bool { return w.To <= w.From }

func (w Window) clip(o Window) Window {
	return Window{From: max(w.From, o.From), To: min(w.To, o.To)}
}

// Interval — занятое время.
type Interval struct {
	Start, End time.Time
	Title      string
}

// Item — дело, которому нужен слот.
type Item struct {
	Day       time.Time // полночь дня; нулевая — день не назван
	LastDay   time.Time // до какого дня включительно можно переносить; нулевая — только Day (или неделя вперёд)
	Start     int       // желаемое начало или NoTime
	Fixed     bool      // начало назвал человек: не двигаем, даже если занято
	NotBefore int       // «после 18:00» или NoTime
	NotAfter  int       // «до 18:00» или NoTime
	Window    Window    // «вечером»: искать только здесь
	Prefer    []Window  // где лучше, по убыванию
	Duration  time.Duration
	AllDay    bool
	AfterPrev bool // «потом …»: не раньше конца предыдущего дела
	Eve       bool // подготовка: к раннему сроку её делают накануне
	Break     bool // перерыв: буфер не нужен, при нехватке места пропускается
}

// Slot — найденное место.
type Slot struct {
	Start, End time.Time
	AllDay     bool
	Picked     bool   // время подобрал планировщик, а не человек
	Moved      bool   // желаемое время было занято, сдвинули
	Clash      string // название события, с которым пересекается закреплённое время
	Dropped    bool   // перерыву не нашлось места
}

// Limit — границы дня из заметки пользователя. Days пусто — для любого дня.
type Limit struct {
	Days      []time.Weekday
	NotBefore int
	NotAfter  int
}

// WeeklyBusy — регулярная занятость, которой может не быть в календаре.
type WeeklyBusy struct {
	Days     []time.Weekday
	From, To int
}

// Prefs — предпочтения пользователя.
type Prefs struct {
	Day    Window // когда вообще можно ставить дела
	Buffer time.Duration
	Limits []Limit
	Weekly []WeeklyBusy
}

// DefaultPrefs — рабочие границы, если о пользователе ничего не известно.
func DefaultPrefs() Prefs {
	return Prefs{Day: Window{From: 8 * 60, To: 22 * 60}, Buffer: 10 * time.Minute}
}

// Place находит место каждому делу. Порядок результата совпадает с порядком items.
//
// Закреплённые дела расставляются первыми и не двигаются; остальные обходят и календарь, и их, и друг друга.
func Place(now time.Time, items []Item, busy []Interval, prefs Prefs) []Slot {
	p := &placer{now: now, prefs: prefs, taken: append([]Interval(nil), busy...)}
	p.addWeekly(items)
	p.sort()

	out := make([]Slot, len(items))
	for i, it := range items {
		switch {
		case it.AllDay:
			day := it.Day
			if day.IsZero() {
				day = midnight(now)
			}
			out[i] = Slot{Start: day, End: day.AddDate(0, 0, 1), AllDay: true}
		case it.Fixed && it.Start != NoTime:
			start := at(p.dayOr(it.Day), it.Start)
			s := Slot{Start: start, End: start.Add(it.Duration)}
			s.Clash = p.clash(s.Start, s.End)
			out[i] = s
			p.occupy(s)
		}
	}
	for i, it := range items {
		if !out[i].Start.IsZero() {
			continue
		}
		var prev *Slot
		if it.AfterPrev && i > 0 && !out[i-1].AllDay && !out[i-1].Dropped {
			prev = &out[i-1]
		}
		out[i] = p.fit(it, prev)
		if !out[i].Dropped {
			p.occupy(out[i])
		}
	}
	return out
}

type placer struct {
	now   time.Time
	prefs Prefs
	taken []Interval
}

// addWeekly разворачивает «репетитор по вторникам в 18:00» в занятые интервалы на нужные дни.
func (p *placer) addWeekly(items []Item) {
	if len(p.prefs.Weekly) == 0 {
		return
	}
	first, last := midnight(p.now), midnight(p.now).AddDate(0, 0, horizonDays)
	for _, it := range items {
		for _, d := range []time.Time{it.Day, it.LastDay} {
			if !d.IsZero() && d.After(last) {
				last = d
			}
		}
	}
	if last.After(first.AddDate(0, 2, 0)) {
		last = first.AddDate(0, 2, 0)
	}
	for d := first; !d.After(last); d = d.AddDate(0, 0, 1) {
		for _, w := range p.prefs.Weekly {
			if onDay(w.Days, d.Weekday()) {
				p.taken = append(p.taken, Interval{Start: at(d, w.From), End: at(d, w.To), Title: "регулярная занятость"})
			}
		}
	}
}

func (p *placer) sort() {
	sort.Slice(p.taken, func(i, j int) bool { return p.taken[i].Start.Before(p.taken[j].Start) })
}

func (p *placer) occupy(s Slot) {
	if s.AllDay {
		return
	}
	i := sort.Search(len(p.taken), func(i int) bool { return p.taken[i].Start.After(s.Start) })
	p.taken = append(p.taken, Interval{})
	copy(p.taken[i+1:], p.taken[i:])
	p.taken[i] = Interval{Start: s.Start, End: s.End}
}

func (p *placer) clash(start, end time.Time) string {
	for _, b := range p.taken {
		if b.Title != "" && b.Start.Before(end) && b.End.After(start) {
			return b.Title
		}
	}
	return ""
}

func (p *placer) dayOr(d time.Time) time.Time {
	if d.IsZero() {
		return midnight(p.now)
	}
	return d
}

// fit ищет место гибкому делу: сначала там, где просили, потом рядом, потом где угодно.
func (p *placer) fit(it Item, prev *Slot) Slot {
	if it.Duration <= 0 {
		it.Duration = 30 * time.Minute
	}
	notEarlier := p.now.Add(lead)
	if prev != nil && prev.End.After(notEarlier) {
		notEarlier = prev.End
	}
	days := p.days(it, prev)

	// Модель назвала конкретное время: берём его или ближайшее свободное в тот же день.
	if it.Start != NoTime {
		want := at(days[0], it.Start)
		if s, ok := p.nearest(days[0], want, it, notEarlier); ok {
			s.Moved = !s.Start.Equal(want)
			return s
		}
		if it.Break {
			return Slot{Dropped: true}
		}
	}

	// «к 9 утра подготовить слайды»: утром до срока не успеть, делаем накануне.
	if it.Eve && it.NotAfter != NoTime && it.NotAfter <= earlyDeadline && days[0].After(midnight(p.now)) {
		eve := it
		eve.Day, eve.LastDay, eve.NotAfter = days[0].AddDate(0, 0, -1), time.Time{}, NoTime
		if s, ok := p.anywhere(p.days(eve, prev), eve, notEarlier); ok {
			return s
		}
	}
	if s, ok := p.anywhere(days, it, notEarlier); ok {
		return s
	}
	return p.forced(days[0], it, notEarlier)
}

// anywhere перебирает дни и окна от лучших к приемлемым.
func (p *placer) anywhere(days []time.Time, it Item, notEarlier time.Time) (Slot, bool) {
	buffer := p.prefs.Buffer
	if it.Break {
		buffer = 0
	}
	// 1. Предпочтительные окна в ближайшие два дня.
	for i, day := range days {
		if i > 1 {
			break
		}
		for _, w := range it.Prefer {
			if s, ok := p.search(day, w, it, notEarlier, buffer); ok {
				return s, true
			}
		}
	}
	// 2. Любое время в разумных границах дня, день за днём.
	for _, day := range days {
		if s, ok := p.search(day, p.prefs.Day, it, notEarlier, buffer); ok {
			return s, true
		}
	}
	// 3. Впритык и с выходом за привычные границы.
	for _, day := range days {
		if s, ok := p.search(day, Window{From: earliest, To: 23*60 + 59}, it, notEarlier, 0); ok {
			return s, true
		}
	}
	return Slot{}, false
}

// days — дни-кандидаты по порядку.
func (p *placer) days(it Item, prev *Slot) []time.Time {
	today := midnight(p.now)
	first, last := it.Day, it.LastDay
	switch {
	case first.IsZero() && prev != nil:
		first = midnight(prev.Start)
	case first.IsZero():
		first = today
	}
	if first.Before(today) {
		first = today
	}
	if last.IsZero() {
		last = first
		if it.Day.IsZero() {
			last = first.AddDate(0, 0, horizonDays-1)
		}
	}
	if last.Before(first) {
		last = first
	}
	var out []time.Time
	for d := first; !d.After(last) && len(out) < 31; d = d.AddDate(0, 0, 1) {
		out = append(out, d)
	}
	return out
}

// bounds — в каком промежутке дня вообще можно ставить это дело.
func (p *placer) bounds(day time.Time, w Window, it Item) Window {
	if w.empty() {
		w = p.prefs.Day
	}
	if !it.Window.empty() {
		w = it.Window
	}
	if it.NotBefore != NoTime {
		w.From = max(it.NotBefore, 0)
		w.To = max(w.To, min(it.NotBefore+4*60, dayMinutes))
	}
	if it.NotAfter != NoTime {
		w.To = min(w.To, it.NotAfter)
		if w.To-w.From < int(it.Duration.Minutes()) {
			w.From = min(w.From, earliest)
		}
	}
	// Личные границы важнее привычных окон, но не важнее прямой просьбы.
	if it.NotBefore == NoTime && it.NotAfter == NoTime {
		personal := w
		for _, l := range p.prefs.Limits {
			if !onDay(l.Days, day.Weekday()) {
				continue
			}
			if l.NotBefore != NoTime {
				personal.From = max(personal.From, l.NotBefore)
			}
			if l.NotAfter != NoTime {
				personal.To = min(personal.To, l.NotAfter)
			}
		}
		// «Не ставь дела позже 18», но сейчас просят «вечером»: просьба побеждает, иначе места не останется вовсе.
		if it.Window.empty() || personal.To-personal.From >= int(it.Duration.Minutes()) {
			w = personal
		}
	}
	return w
}

// search — самое раннее свободное место в окне.
func (p *placer) search(day time.Time, w Window, it Item, notEarlier time.Time, buffer time.Duration) (Slot, bool) {
	w = p.bounds(day, w, it)
	if w.empty() {
		return Slot{}, false
	}
	from, to := at(day, w.From), at(day, w.To)
	if notEarlier.After(from) {
		from = notEarlier
	}
	start := roundUp(from)
	for _, b := range p.taken {
		if !b.End.Add(buffer).After(start) {
			continue
		}
		if !b.Start.Add(-buffer).Before(start.Add(it.Duration)) {
			break // до этого события помещаемся; следующие — ещё позже
		}
		start = roundUp(b.End.Add(buffer))
	}
	end := start.Add(it.Duration)
	if end.After(to) {
		return Slot{}, false
	}
	return Slot{Start: start, End: end, Picked: true}, true
}

// nearest — желаемое время, а если занято — ближайшее свободное в тот же день, раньше или позже.
func (p *placer) nearest(day, want time.Time, it Item, notEarlier time.Time) (Slot, bool) {
	free := func(start time.Time) bool {
		if start.Before(notEarlier) || !start.Add(it.Duration).Before(at(day, dayMinutes+1)) {
			return false
		}
		return !p.overlaps(start, start.Add(it.Duration))
	}
	if free(want) {
		return Slot{Start: want, End: want.Add(it.Duration)}, true
	}
	reach := 14 * time.Hour
	if it.Break {
		reach = 45 * time.Minute
	}
	lo, hi := at(day, p.prefs.Day.From), at(day, p.prefs.Day.To)
	base := roundUp(want)
	for step := time.Duration(0); step <= reach; step += grid {
		if later := base.Add(step); free(later) && !later.Add(it.Duration).After(hi) {
			return Slot{Start: later, End: later.Add(it.Duration)}, true
		}
		if earlier := base.Add(-step); free(earlier) && !earlier.Before(lo) {
			return Slot{Start: earlier, End: earlier.Add(it.Duration)}, true
		}
	}
	return Slot{}, false
}

func (p *placer) overlaps(start, end time.Time) bool {
	for _, b := range p.taken {
		if b.Start.Before(end) && b.End.After(start) {
			return true
		}
	}
	return false
}

// forced — свободного места нет вовсе: ставим вплотную к сроку и честно сообщаем о пересечении.
func (p *placer) forced(day time.Time, it Item, notEarlier time.Time) Slot {
	if it.Break {
		return Slot{Dropped: true}
	}
	w := p.bounds(day, Window{}, it)
	start := at(day, w.From)
	if it.NotAfter != NoTime {
		start = at(day, it.NotAfter).Add(-it.Duration)
	}
	if start.Before(notEarlier) {
		start = roundUp(notEarlier)
	}
	// Рядом с нужным часом место ещё может найтись, пусть и за привычными границами дня.
	if s, ok := p.nearest(day, start, it, notEarlier); ok && (it.NotAfter == NoTime || !s.End.After(at(day, it.NotAfter))) {
		s.Picked = true
		return s
	}
	s := Slot{Start: start, End: start.Add(it.Duration), Picked: true}
	s.Clash = p.clash(s.Start, s.End)
	return s
}

// ─── Время ─────────────────────────────────────────────────────────────────

func midnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

// at — минута дня; через time.Date, чтобы перевод часов не сдвигал время.
func at(day time.Time, minute int) time.Time {
	y, m, d := day.Date()
	return time.Date(y, m, d, 0, minute, 0, 0, day.Location())
}

func roundUp(t time.Time) time.Time {
	r := t.Truncate(time.Minute)
	if r.Before(t) {
		r = r.Add(time.Minute)
	}
	if off := time.Duration(r.Minute()%int(grid.Minutes())) * time.Minute; off > 0 {
		r = r.Add(grid - off)
	}
	return r
}

func onDay(days []time.Weekday, d time.Weekday) bool {
	if len(days) == 0 {
		return true
	}
	for _, x := range days {
		if x == d {
			return true
		}
	}
	return false
}
