// Package quickadd разбирает короткие русские фразы («завтра в 15:00 созвон с Аней на полчаса»)
// в дела для календаря — без сети, базы и языковой модели.
//
// Разбор детерминированный: одинаковый текст при одинаковом now даёт одинаковый результат.
// Если пакет не уверен, что понял фразу целиком, он честно говорит об этом (Result.Ready == false),
// и вызывающий код отдаёт текст языковой модели.
package quickadd

import (
	"strings"
	"time"
	"unicode"
)

// NoTime — «время не названо» в полях, где хранятся минуты от полуночи.
const NoTime = -1

// maxTasks — больше дел за одно сообщение быстрый путь не создаёт.
const maxTasks = 12

// Part — часть дня, если точное время не названо.
type Part string

// Части дня. Окна в часах для каждой задаёт планировщик.
const (
	PartAny       Part = ""
	PartMorning   Part = "morning"   // утром, до обеда
	PartLunch     Part = "lunch"     // в обед
	PartDay       Part = "day"       // днём
	PartAfternoon Part = "afternoon" // после обеда
	PartEvening   Part = "evening"   // вечером, после работы
	PartLate      Part = "late"      // перед сном
	PartNight     Part = "night"     // ночью
)

// Task — одно распознанное дело. Даты — полночь дня в таймзоне now.
type Task struct {
	Title    string
	Date     time.Time // нулевая — день не назван
	SoftDate bool      // «на следующей неделе»: день можно двигать вперёд от Date
	DayGuess bool      // день не назван: Date — ближайший, когда это время ещё не прошло
	Due      time.Time // «до пятницы»: крайний день; сам день выбирает планировщик
	Start    int       // минуты от полуночи или NoTime
	After    int       // «после 18:00» или NoTime
	Deadline int       // «до 18:00» или NoTime
	Duration int       // минуты; 0 — не названа
	AllDay   bool
	Part     Part
	High     bool // срочно, важно
	Follows  bool // «потом …»: стоит после предыдущего дела
}

// Span — распознанный кусок исходного текста. Границы в единицах UTF-16 — как индексы строк в JavaScript.
type Span struct {
	From, To int
	Kind     string // date, time, part, duration, priority
}

// Reason — почему быстрый разбор не берётся за фразу сам.
type Reason string

// Причины отказа.
const (
	ReasonNone      Reason = ""
	ReasonEmpty     Reason = "empty"     // пустой текст
	ReasonNoTitle   Reason = "no_title"  // есть время, но не сказано, что делать
	ReasonPlanning  Reason = "planning"  // просят распланировать, а не записать
	ReasonRecurring Reason = "recurring" // повторяющееся дело
	ReasonRelative  Reason = "relative"  // время привязано к другому событию
	ReasonUnclear   Reason = "unclear"   // осталось непонятое указание времени
	ReasonLong      Reason = "long"      // длинный связный рассказ
	ReasonQuestion  Reason = "question"  // вопрос, а не дело
	ReasonEdit      Reason = "edit"      // просят изменить существующее дело
	ReasonNumber    Reason = "number"    // «ужин 19»: день, время или количество — Result.Ask
)

// Result — итог разбора.
type Result struct {
	Tasks  []Task
	Spans  []Span
	Ready  bool // можно создавать дела без ИИ
	Reason Reason
	Ask    *Ask // какое число уточнить, если Reason == ReasonNumber
}

// Ask — число, которое можно понять по-разному, и день, которым оно было бы.
type Ask struct {
	From, To int // границы числа в тексте, UTF-16
	Date     time.Time
}

// Parse разбирает текст относительно момента now (таймзона берётся из now).
func Parse(text string, now time.Time) Result {
	if strings.TrimSpace(text) == "" {
		return Result{Reason: ReasonEmpty}
	}
	s := newScanner(text, now)
	s.scan()
	s.bareDays()
	s.holidays()
	groups := s.split()
	if len(groups) > 4*maxTasks {
		return Result{Spans: s.spans(text), Reason: ReasonLong}
	}
	reason := s.route(groups)

	res := Result{Spans: s.spans(text)}
	var carry Task // заголовок «завтра:» перед списком
	carried := false
	unclear, pending := s.unsure, false
	for _, g := range groups {
		t, ok := s.build(g)
		if !ok {
			unclear = true
		}
		if t.Title == "" {
			if !t.Date.IsZero() || !t.Due.IsZero() || t.Part != PartAny {
				carry, carried, pending = t, true, true
			}
			unclear = unclear || t.Start != NoTime || t.After != NoTime || t.Deadline != NoTime || t.Duration > 0
			continue
		}
		if carried {
			pending = false
			// «завтра:» над списком относится и к делам со временем: их день до этого был только догадкой
			named := !carry.Date.IsZero() && !carry.DayGuess
			if t.Due.IsZero() && (t.Date.IsZero() || t.DayGuess && named) {
				t.Date, t.Due, t.SoftDate = carry.Date, carry.Due, carry.SoftDate
				t = s.settle(t, g)
				t.DayGuess = carry.DayGuess
			}
			if t.Part == PartAny && t.Start == NoTime && t.Deadline == NoTime {
				t.Part = carry.Part
			}
		}
		res.Tasks = append(res.Tasks, t)
	}
	s.inheritDates(res.Tasks, groups)

	switch {
	case reason != ReasonNone:
		res.Reason = reason
	case len(res.Tasks) == 0:
		res.Reason = ReasonNoTitle
	case s.asked != nil:
		res.Reason = ReasonNumber
		res.Ask = &Ask{Date: s.asked.date}
		res.Ask.From, res.Ask.To = utf16Span(text, s.t[s.asked.token].from, s.t[s.asked.token].to)
	case unclear, pending:
		res.Reason = ReasonUnclear
	case len(res.Tasks) > maxTasks:
		res.Reason = ReasonLong
	default:
		res.Ready = true
	}
	return res
}

// ─── Разделение на дела ────────────────────────────────────────────────────

type sepKind uint8

const (
	sepNone     sepKind = iota
	sepLine             // новая строка, «;»
	sepComma            // запятая
	sepDot              // точка между предложениями
	sepAnd              // «и», «а»
	sepThen             // «потом», «затем», «после этого»
	sepImplicit         // без знаков: «в 10 созвон в 12 обед»
)

// group — диапазон токенов одного дела.
type group struct {
	from, to int
	sep      sepKind // чем отделено от предыдущего
}

func (s *scanner) split() []group {
	var out []group
	for a := 0; a < len(s.t); {
		b := a
		for b < len(s.t) && s.t[b].kind != kindBreak {
			b++
		}
		a = s.skipBullet(a, b)
		line := s.splitLine(a, b)
		if len(line) > 0 {
			line[0].sep = sepLine
			out = append(out, line...)
		}
		a = b + 1
	}
	return s.joinLines(out)
}

// joinLines приклеивает строку из одних указаний времени к делу рядом: «Стоматолог⏎завтра в 15:00»,
// «завтра в 10⏎созвон с Аней». Заголовок без часа («завтра:») относится ко всему списку — его разбирает Parse.
func (s *scanner) joinLines(groups []group) []group {
	var out []group
	for i := 0; i < len(groups); i++ {
		g := groups[i]
		if s.titleWords(g.from, g.to) > 0 {
			out = append(out, g)
			continue
		}
		hasTime, hasDate := s.whenIn(g)
		if !hasTime && !hasDate && !s.hasDuration(g) {
			out = append(out, g)
			continue
		}
		bare := func(n group) bool { // у соседа есть название и нет своего времени
			t, d := s.whenIn(n)
			return s.titleWords(n.from, n.to) > 0 && !t && !d
		}
		if i+1 < len(groups) && s.hasClock(g) && bare(groups[i+1]) {
			groups[i+1] = s.join(g, groups[i+1])
			continue
		}
		if n := len(out); n > 0 && i+1 == len(groups) && bare(out[n-1]) {
			out[n-1] = s.join(out[n-1], g)
			continue
		}
		out = append(out, g)
	}
	return out
}

// join объединяет соседние группы; перевод строки между ними перестаёт быть границей.
func (s *scanner) join(a, b group) group {
	for k := a.to; k < b.from; k++ {
		s.t[k].mark = markFiller
	}
	return group{from: a.from, to: b.to, sep: a.sep}
}

func (s *scanner) hasClock(g group) bool {
	for i := range s.facts {
		if f := &s.facts[i]; f.from >= g.from && f.from < g.to && (f.mark == markTime || f.mark == markDeadline) {
			return true
		}
	}
	return false
}

func (s *scanner) hasDuration(g group) bool {
	for i := range s.facts {
		if f := &s.facts[i]; f.from >= g.from && f.from < g.to && f.mark == markDuration {
			return true
		}
	}
	return false
}

// skipBullet убирает маркер списка в начале строки: «- », «• », «1. », «2) ».
func (s *scanner) skipBullet(a, b int) int {
	for a < b && s.t[a].kind == kindPunct && s.t[a].mark == markNone && strings.Contains("-•*·▪◦●○□☐✓[]", s.t[a].norm) {
		s.t[a].mark = markFiller
		a++
	}
	if a+1 < b && s.t[a].kind == kindNum && s.t[a].mark == markNone && (s.punct(a+1, ")") || s.punct(a+1, ".")) &&
		s.tight(a+1) && a+2 < b && s.t[a+2].gap {
		s.t[a].mark, s.t[a+1].mark = markFiller, markFiller
		a += 2
	}
	return a
}

// splitLine делит строку по разделителям, а затем склеивает куски обратно,
// если они явно относятся к одному делу («купить молоко, хлеб и яйца»).
func (s *scanner) splitLine(a, b int) []group {
	var pieces []group
	start, sep := a, sepNone
	flush := func(to int, next sepKind, resume int) {
		if to > start {
			pieces = append(pieces, group{from: start, to: to, sep: sep})
			sep = next
		} else if next > sep {
			sep = next
		}
		start = resume
	}
	for k := a; k < b; {
		kind, n := s.separator(k, b)
		if kind == sepNone {
			k++
			continue
		}
		flush(k, kind, k+n)
		k += n
	}
	if start < b {
		pieces = append(pieces, group{from: start, to: b, sep: sep})
	}

	var cut []group
	for _, p := range pieces {
		cut = append(cut, s.cutImplicit(p)...)
	}
	if len(cut) == 0 {
		return nil
	}
	out := cut[:1:1]
	for _, p := range cut[1:] {
		last := &out[len(out)-1]
		if s.startsNewTask(*last, p) {
			out = append(out, p)
		} else {
			last.to = p.to
		}
	}
	return out
}

func (s *scanner) separator(k, end int) (sepKind, int) {
	t := s.t[k]
	if t.mark != markNone {
		return sepNone, 0
	}
	if t.kind == kindPunct {
		switch t.norm {
		case ",":
			if s.isNum(k-1) && s.isNum(k+1) && s.tight(k) && s.tight(k+1) {
				return sepNone, 0
			}
			return sepComma, 1
		case ".":
			if k+1 < end && s.t[k+1].gap && k > 0 && len([]rune(s.t[k-1].raw)) > 2 {
				r := []rune(s.t[k+1].raw)[0]
				if unicode.IsUpper(r) || unicode.IsDigit(r) {
					return sepDot, 1
				}
			}
		}
		return sepNone, 0
	}
	switch t.norm {
	case "потом", "затем", "далее", "следом":
		return sepThen, 1
	case "после":
		if w := s.w(k + 1); w == "этого" || w == "чего" {
			return sepThen, 2
		}
	case "и", "а", "плюс":
		return sepAnd, 1
	}
	return sepNone, 0
}

// cutImplicit находит второе время внутри куска без знаков препинания: «в 10 созвон в 12 обед».
func (s *scanner) cutImplicit(p group) []group {
	type run struct{ from, to int }
	var runs []run
	for k := p.from; k < p.to; {
		if !isWhen(s.t[k].mark) {
			k++
			continue
		}
		r := run{from: k}
		hasTime := false
		for k < p.to && isWhen(s.t[k].mark) {
			hasTime = hasTime || s.t[k].mark != markDate
			k++
		}
		r.to = k
		if hasTime {
			runs = append(runs, r)
		}
	}
	if len(runs) < 2 {
		return []group{p}
	}
	var out []group
	from := p.from
	sep := p.sep
	for i := 1; i < len(runs); i++ {
		next := p.to
		if i+1 < len(runs) {
			next = runs[i+1].from
		}
		if s.titleWords(from, runs[i].from) == 0 || s.titleWords(runs[i].to, next) == 0 || has(prepositions, s.firstTitleWord(runs[i].to, next)) {
			continue
		}
		out = append(out, group{from: from, to: runs[i].from, sep: sep})
		from, sep = runs[i].from, sepImplicit
	}
	return append(out, group{from: from, to: p.to, sep: sep})
}

var prepositions = set("с", "со", "в", "во", "на", "по", "к", "ко", "у", "о", "об", "для", "за", "из", "от", "до", "без", "про", "при", "под", "над")

func isWhen(m mark) bool {
	return m == markDate || m == markTime || m == markDeadline || m == markPart
}

// startsNewTask решает, начинает ли кусок p новое дело или продолжает g.
func (s *scanner) startsNewTask(g, p group) bool {
	if s.titleWords(p.from, p.to) == 0 || s.titleWords(g.from, g.to) == 0 || s.firstTitleWord(p.from, p.to) == "" {
		return false // одни указания времени без названия — часть соседнего дела
	}
	if p.sep == sepThen || p.sep == sepImplicit {
		return true
	}
	gTime, gDate := s.whenIn(g)
	pTime, pDate := s.whenIn(p)
	if pTime && gTime { // у одного дела не бывает двух времён
		return true
	}
	if (pTime || pDate) && s.startsWithWhen(p) {
		return true
	}
	first, prev := s.firstTitleWord(p.from, p.to), s.firstTitleWord(g.from, g.to)
	switch p.sep {
	case sepComma:
		return isInfinitive(first) && isInfinitive(prev)
	case sepDot:
		return (isInfinitive(first) && isInfinitive(prev)) || gTime || gDate
	}
	return false
}

func (s *scanner) whenIn(g group) (hasTime, hasDate bool) {
	for k := g.from; k < g.to; k++ {
		switch s.t[k].mark {
		case markDate:
			hasDate = true
		case markTime, markDeadline, markPart:
			hasTime = true
		}
	}
	return hasTime, hasDate
}

func (s *scanner) startsWithWhen(g group) bool {
	for k := g.from; k < g.to; k++ {
		if s.t[k].mark == markNone && (s.t[k].kind == kindPunct || has(leadFillers, s.t[k].norm)) {
			continue
		}
		return isWhen(s.t[k].mark)
	}
	return false
}

func (s *scanner) titleWords(from, to int) int {
	n := 0
	for k := from; k < to; k++ {
		if s.t[k].mark == markNone && s.t[k].kind != kindPunct && !has(leadFillers, s.t[k].norm) {
			n++
		}
	}
	return n
}

func (s *scanner) firstTitleWord(from, to int) string {
	for k := from; k < to; k++ {
		if s.t[k].mark == markNone && s.t[k].kind == kindWord && !has(leadFillers, s.t[k].norm) && !has(createVerbs, s.t[k].norm) {
			return s.t[k].norm
		}
	}
	return ""
}

// ─── Сборка дела ───────────────────────────────────────────────────────────

// build собирает дело из диапазона токенов; ok == false — внутри противоречие или непонятое время.
func (s *scanner) build(g group) (t Task, ok bool) {
	t = Task{Start: NoTime, After: NoTime, Deadline: NoTime, Follows: g.sep == sepThen}
	ok = true
	onto := false
	for i := range s.facts {
		f := &s.facts[i]
		if f.from < g.from || f.from >= g.to {
			continue
		}
		switch f.mark {
		case markDate:
			target := &t.Date
			if f.due {
				target = &t.Due
			}
			if !target.IsZero() && !target.Equal(f.date) {
				ok = false
			}
			*target = f.date
			t.SoftDate = t.SoftDate || f.soft
			onto = f.onto
		case markPart:
			if t.Part != PartAny && t.Part != f.part {
				ok = false
			}
			t.Part = f.part
		case markDuration:
			t.AllDay = t.AllDay || f.allDay
			if f.minute > 0 {
				if t.Duration > 0 {
					ok = false
				}
				t.Duration = f.minute
			}
		case markPriority:
			t.High = true
		}
	}
	t.Title = s.title(g.from, g.to)
	if s.leftover(g) {
		ok = false
	}
	clocks, starts, ranges := 0, 0, 0
	for i := range s.facts {
		f := &s.facts[i]
		if f.from < g.from || f.from >= g.to || (f.mark != markTime && f.mark != markDeadline) {
			continue
		}
		clocks++
		if f.mark == markTime && !f.after {
			starts++
		}
		if f.hasEnd {
			ranges++
			// «поправить слайды 10-15»: дня нет, предлога нет — время это или номера, неизвестно
			if f.vague || f.loose && t.Date.IsZero() && f.from > g.from {
				ok = false
			}
		} else if !f.exact && s.doubtful(f.clock, t) {
			ok = false
		}
	}
	if t.AllDay && clocks == 1 && ranges == 1 {
		t.AllDay = false // «весь день с 10 до 18» — это с 10 до 18
	}
	// «Купить билеты на субботу», «сделать уроки на завтра» — успеть к этому дню, а не заниматься этим в тот день.
	// «Созвон на завтра» и «вызвать мастера на завтра на 10» — сам день.
	if onto && clocks == 0 && t.Part == PartAny && t.Due.IsZero() {
		if first := normalizeWord(strings.SplitN(t.Title, " ", 2)[0]); isInfinitive(first) && !has(moveToDay, first) {
			t.Due, t.Date = t.Date, time.Time{}
		}
	}
	t = s.settle(t, g)
	switch {
	case starts > 1, clocks > 2: // «в 10 и в 15 созвоны» — одним делом не выразить
		ok = false
	case t.AllDay && clocks > 0:
		ok = false
	case !t.Due.IsZero() && t.Start != NoTime: // «к среде 15:00»: срок с часом планировщик пока не умеет
		ok = false
	case clocks == 2 && (t.Start == NoTime || t.Duration == 0): // «после 10 до 12» и другие спорные пары
		ok = false
	}
	return t, ok
}

// doubtful — «завтра в 5:30 встретить Олю»: рано утром или вечером? Ошибка на 12 часов дороже вопроса.
func (s *scanner) doubtful(c clock, t Task) bool {
	if c.mer != merNone || c.zero || c.h < 1 || c.h > 6 || t.Part != PartAny {
		return false
	}
	if t.Date.IsZero() || t.Date.Equal(s.today) { // сегодня это почти всегда ближайшее время
		return false
	}
	words := strings.Fields(normalizeWord(t.Title))
	if c.digital { // вслух половина шестого — это вечер, а «5:30» на часах бывает и утром
		return dayHint(words) == hintNone && !hasAnyStem(words, travelStems)
	}
	return !c.minutes && hasAnyStem(words, travelStems) // «завтра в 6 поезд»
}

// settle переводит время из слов в минуты: теперь известны дата, часть дня и само дело.
func (s *scanner) settle(t Task, g group) Task {
	explicitDate := t.Date
	t.DayGuess = t.Date.IsZero()
	visit := false
	for i := range s.facts {
		f := &s.facts[i]
		if f.from < g.from || f.from >= g.to || (f.mark != markTime && f.mark != markDeadline) {
			continue
		}
		if f.exact {
			t.Start = f.clock.h*60 + f.clock.m
			continue
		}
		c := f.clock
		if f.hasEnd {
			start, end := s.resolveRange(c, f.end, t)
			t.Start, t.Duration = start, end-start
			t.Date = s.dateFor(explicitDate, start)
			continue
		}
		minute := s.resolve(c, t)
		if f.mark == markDeadline && minute == 24*60 {
			minute-- // «до полуночи» — это ещё сегодня
		}
		switch {
		case f.mark == markDeadline:
			t.Deadline, visit = minute, f.visit
		case f.after:
			t.After = minute
		default:
			t.Start = minute
		}
		if t.Date.IsZero() && t.Due.IsZero() || !explicitDate.IsZero() {
			t.Date = s.dateFor(explicitDate, minute)
		}
	}
	// «к 9 быть в офисе» — это время прихода, а не крайний срок
	first := normalizeWord(strings.SplitN(t.Title, " ", 2)[0])
	if t.Deadline != NoTime && t.Start == NoTime && (has(arrivalVerbs, first) || visit && (has(visitVerbs, first) || has(prepositions, first))) {
		t.Start, t.Deadline = t.Deadline, NoTime
	}
	// «в 10 до 12» — начало и конец
	if t.Start != NoTime && t.Deadline != NoTime {
		if t.Deadline > t.Start && t.Duration == 0 {
			t.Duration = t.Deadline - t.Start
		}
		t.Deadline = NoTime
	}
	if t.Start >= 24*60 {
		t.Start -= 24 * 60
	}
	if t.Start != NoTime || t.Deadline != NoTime {
		t.Part = PartAny
	}
	// «вечером погулять» без даты — ближайший вечер.
	if t.Part != PartAny && t.Date.IsZero() && t.Due.IsZero() {
		t.Date = s.today
		if s.now.Hour()*60+s.now.Minute() > partEnd[t.Part]-60 {
			t.Date = s.today.AddDate(0, 0, 1)
		}
	}
	return t
}

// moveToDay — «оставить уборку на завтра»: здесь «на завтра» — сам день.
var moveToDay = set("оставить", "отложить", "запланировать", "назначить", "поставить", "записать", "перенести")

var visitVerbs = set("отвезти", "отвести", "забрать", "заехать", "зайти", "выехать", "встретить")

var arrivalVerbs = set("быть", "прийти", "приехать", "подойти", "подъехать", "явиться", "приходить")

// partEnd — до какой минуты суток ещё имеет смысл планировать на эту часть дня.
var partEnd = map[Part]int{
	PartMorning: 12 * 60, PartLunch: 14 * 60, PartDay: 17 * 60, PartAfternoon: 18 * 60,
	PartEvening: 23 * 60, PartLate: 24 * 60, PartNight: 24 * 60,
}

// dateFor — день для названного времени: сегодня, если оно ещё впереди, иначе завтра.
// minute ≥ 1440 означает «после полуночи», то есть следующий день.
func (s *scanner) dateFor(explicit time.Time, minute int) time.Time {
	d := explicit
	now := s.now.Hour()*60 + s.now.Minute()
	if d.IsZero() {
		d = s.today
		if minute < 24*60 && minute <= now {
			d = d.AddDate(0, 0, 1)
		}
	}
	if minute >= 24*60 {
		d = d.AddDate(0, 0, 1)
	}
	return d
}

// resolve угадывает 12-часовую запись: «в 3» — это 15:00, «в 7» перед пробежкой — 07:00.
// Возвращает минуты от полуночи; значения ≥ 1440 относятся к следующему дню.
func (s *scanner) resolve(c clock, t Task) int {
	h := c.h
	at := func(hour int) int { return hour*60 + c.m }
	if h == 24 {
		return 24 * 60
	}
	title := normalizeWord(t.Title)
	isToday := t.Date.IsZero() || t.Date.Equal(s.today)
	night := func(hour int) int { // ночные часы относятся к наступающей ночи
		if isToday && at(hour) <= s.now.Hour()*60+s.now.Minute() {
			return at(hour + 24)
		}
		return at(hour)
	}
	switch c.mer {
	case merMorning:
		return at(h % 12)
	case merDay:
		if h < 7 {
			h += 12
		}
		return at(h)
	case merEvening:
		if h == 12 {
			return 24 * 60
		}
		if h < 12 {
			h += 12
		}
		return at(h)
	case merNight:
		if h == 12 {
			return at(24)
		}
		if h >= 9 && h < 12 {
			return at(h + 12)
		}
		return night(h)
	}
	if h == 0 {
		return night(0)
	}
	if h > 12 || c.zero {
		return at(h)
	}
	switch t.Part {
	case PartMorning:
		return at(h)
	case PartEvening, PartLate:
		if h >= 4 && h < 12 {
			return at(h + 12)
		}
	case PartNight:
		if h >= 9 && h < 12 {
			return at(h + 12)
		}
		if h == 12 {
			return at(24)
		}
		return night(h)
	case PartDay, PartAfternoon, PartLunch:
		if h < 7 {
			return at(h + 12)
		}
		return at(h)
	}
	if h == 12 {
		return at(12)
	}
	words := strings.Fields(title)
	switch hint := dayHint(words); {
	case hint == hintEvening && h >= 5 && h < 10:
		return at(h + 12)
	case hint == hintMorning && h >= 4, !isToday && c.digital && hasAnyStem(words, travelStems):
		return at(h) // «поезд 27.12 в 6:10»: так переписывают время из билета, то есть буквально
	case h <= 6, h == 7 && !c.minutes:
		return at(h + 12)
	}
	// «сегодня в 9» днём — это 21:00. Без слова «сегодня» так можно считать только вечером,
	// и только не для дел, которые бывают днём: «в 10 созвон» в семь вечера — это завтрашнее утро.
	now := s.now.Hour()*60 + s.now.Minute()
	if isToday && at(h) <= now && at(h+12) > now && (!t.Date.IsZero() || now >= 17*60 && !hasAnyStem(words, daytimeStems)) {
		return at(h + 12)
	}
	return at(h)
}

// hint — подсказка из самого дела: к какой половине дня относится голое «в 7».
type hint uint8

const (
	hintNone hint = iota
	hintMorning
	hintEvening
)

func dayHint(words []string) hint {
	for i, w := range words {
		if strings.HasPrefix(w, "зарядк") && i > 0 && words[i-1] != "сделать" && words[i-1] != "делать" {
			continue // «забрать зарядку» — провод, а не гимнастика
		}
		if hasStem(w, morningStems) {
			return hintMorning
		}
		if hasStem(w, eveningStems) {
			return hintEvening
		}
	}
	return hintNone
}

func hasAnyStem(words, stems []string) bool {
	for _, w := range words {
		if hasStem(w, stems) {
			return true
		}
	}
	return false
}

// resolveRange — «с 10 до 12», «с 5 до 7 вечера», «с 9 до 6».
func (s *scanner) resolveRange(a, b clock, t Task) (start, end int) {
	raw := func(c clock) int { return c.h*60 + c.m }
	if a.mer == merNone && b.mer != merNone && a.h <= 12 {
		end = s.resolve(b, t)
		start = raw(a)
		if start+12*60 < end && a.h < 12 {
			start += 12 * 60
		}
		if start < end {
			return start, end
		}
	}
	start = s.resolve(a, t)
	// «с 9 до 6» и «с 8 до 10» рабочего дня: если вечерняя трактовка начала не нужна, берём ближайший конец после него
	for end = raw(b); end <= start; end += 12 * 60 {
		if end > 48*60 {
			break
		}
	}
	if b.mer != merNone {
		if e := s.resolve(b, t); e > start {
			end = e
		}
	}
	return start, end
}

// inheritDates переносит дату на соседние дела: «завтра в 10 созвон, в 12 обед» — оба завтра;
// «купить торт и забрать костюм завтра» — тоже.
func (s *scanner) inheritDates(tasks []Task, groups []group) {
	now := s.now.Hour()*60 + s.now.Minute()
	for i := 1; i < len(tasks); i++ {
		prev, t := tasks[i-1], &tasks[i]
		if prev.Date.IsZero() && prev.Due.IsZero() || s.hasOwnDate(groups, i, tasks) {
			continue
		}
		if prev.Date.IsZero() {
			if t.Date.IsZero() && t.Start == NoTime && t.Deadline == NoTime {
				t.Due = prev.Due
			}
			continue
		}
		// «сегодня тренировка в 7 и в 9 сауна»: девять утра уже прошло, значит, девять вечера
		if evening := t.Start + 12*60; prev.Date.Equal(s.today) && t.Start != NoTime && t.Start <= now && prev.Start > now && evening > prev.Start && evening < 24*60 &&
			s.plainHour(groups, i) && !hasAnyStem(strings.Fields(normalizeWord(t.Title)), daytimeStems) {
			t.Start = evening
		}
		late := t.Start == NoTime || t.Start > now || !prev.Date.Equal(s.today)
		if late {
			t.Date, t.SoftDate, t.DayGuess = prev.Date, prev.SoftDate, prev.DayGuess
		}
		if prev.Start >= 20*60 && t.Start != NoTime && t.Start < 12*60 {
			t.Date, t.DayGuess = prev.Date.AddDate(0, 0, 1), prev.DayGuess // «в 23:00 поезд, в 7 утра прибытие»
		}
	}
	// Дата в самом конце фразы относится ко всему перечислению.
	if n := len(tasks); n > 1 && !tasks[n-1].Date.IsZero() && s.dateAtEnd() {
		for i := n - 2; i >= 0; i-- {
			if !tasks[i].Date.IsZero() || !tasks[i].Due.IsZero() || tasks[i].Start != NoTime {
				break
			}
			tasks[i].Date, tasks[i].DayGuess = tasks[n-1].Date, tasks[n-1].DayGuess
		}
	}
}

// groupOf — токены i-го дела: у групп без названия своего дела нет.
func (s *scanner) groupOf(groups []group, i int) (group, bool) {
	for _, g := range groups {
		if s.title(g.from, g.to) == "" {
			continue
		}
		if i == 0 {
			return g, true
		}
		i--
	}
	return group{}, false
}

// hasOwnDate — назвал ли пользователь день именно для i-го дела.
func (s *scanner) hasOwnDate(groups []group, i int, tasks []Task) bool {
	g, ok := s.groupOf(groups, i)
	if !ok {
		return !tasks[i].Date.IsZero()
	}
	for j := range s.facts {
		if f := &s.facts[j]; f.mark == markDate && f.from >= g.from && f.from < g.to {
			return true
		}
	}
	return false
}

// plainHour — время i-го дела названо без «утра» и «вечера»: «в 9».
func (s *scanner) plainHour(groups []group, i int) bool {
	g, ok := s.groupOf(groups, i)
	if !ok {
		return false
	}
	for j := range s.facts {
		if f := &s.facts[j]; f.mark == markTime && f.from >= g.from && f.from < g.to {
			return !f.exact && !f.hasEnd && !f.after && f.clock.mer == merNone && !f.clock.zero
		}
	}
	return false
}

func (s *scanner) dateAtEnd() bool {
	for k := len(s.t) - 1; k >= 0; k-- {
		if s.t[k].kind == kindPunct || s.t[k].kind == kindBreak {
			continue
		}
		return s.t[k].mark == markDate
	}
	return false
}

// ─── Подсветка ─────────────────────────────────────────────────────────────

var spanKinds = map[mark]string{
	markDate: "date", markTime: "time", markDeadline: "time", markPart: "part",
	markDuration: "duration", markPriority: "priority",
}

func (s *scanner) spans(text string) []Span {
	if len(s.facts) == 0 {
		return nil
	}
	rs := []rune(text)
	utf16 := make([]int, len(rs)+1)
	for i, r := range rs {
		n := 1
		if r > 0xFFFF {
			n = 2
		}
		utf16[i+1] = utf16[i] + n
	}
	out := make([]Span, 0, len(s.facts))
	for i := range s.facts {
		f := &s.facts[i]
		if f.to <= f.from {
			continue
		}
		out = append(out, Span{From: utf16[s.t[f.from].from], To: utf16[s.t[f.to-1].to], Kind: spanKinds[f.mark]})
	}
	return out
}

// utf16Span переводит границы из рун в UTF-16 — так считает строки JavaScript.
func utf16Span(text string, from, to int) (int, int) {
	a, b, i := 0, 0, 0
	for _, r := range text {
		n := 1
		if r > 0xFFFF {
			n = 2
		}
		if i < from {
			a += n
		}
		if i < to {
			b += n
		}
		i++
	}
	return a, b
}
