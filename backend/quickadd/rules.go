package quickadd

import (
	"fmt"
	"strings"
	"time"
)

// Rules — ограничения из заметки «Персонализация», которые удалось понять без ИИ:
// «не ставь созвоны раньше 11», «по пятницам без встреч после 16:00», «репетитор по вторникам в 18:00».
// Непонятые части заметки просто не попадают сюда.
type Rules struct {
	Limits []Limit
	Busy   []WeeklyBusy
}

// Limit — границы, в которых можно ставить дела. NoTime — границы нет.
type Limit struct {
	Days      []time.Weekday // пусто — любой день
	NotBefore int
	NotAfter  int
}

// WeeklyBusy — регулярная занятость.
type WeeklyBusy struct {
	Days     []time.Weekday // пусто — каждый день
	From, To int            // минуты от полуночи
}

var weekdayByDative = map[string]time.Weekday{
	"понедельникам": time.Monday, "вторникам": time.Tuesday, "средам": time.Wednesday, "четвергам": time.Thursday,
	"пятницам": time.Friday, "субботам": time.Saturday, "воскресеньям": time.Sunday,
}

var (
	workdays = []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday}
	weekend  = []time.Weekday{time.Saturday, time.Sunday}
)

// ParseRules разбирает заметку по частям, разделённым запятыми и точками. Дни недели действуют
// до конца предложения: «по вт и чт английский в 19:00, созвоны не раньше 11».
func ParseRules(note string) Rules {
	var out Rules
	for _, sentence := range splitClauses(note, ".;\n!") {
		for _, clause := range splitClauses(sentence, ",") {
			days, daily := clauseDays(clause)
			s := newScanner(clause, time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
			s.scan()
			about := s.aboutTasks()
			negative, earlier, later := false, false, false
			for k := range s.t {
				switch s.w(k) {
				case "не", "без", "нельзя", "кроме", "никаких":
					negative = true
				case "раньше":
					earlier = true
				case "позже", "позднее":
					later = true
				}
			}
			if negative && (earlier || later) { // «не раньше 11», «не позже 21:00»
				if minute, ok := s.boundary(earlier); ok {
					l := Limit{Days: days, NotBefore: NoTime, NotAfter: NoTime}
					if earlier {
						l.NotBefore = minute
					} else {
						l.NotAfter = minute
					}
					out.Limits = append(out.Limits, l)
				}
				continue
			}
			for i := range s.facts {
				f := &s.facts[i]
				minute := f.clock.h*60 + f.clock.m
				switch {
				case f.mark == markTime && f.hasEnd:
					from, to := s.resolveRange(f.clock, f.end, Task{Start: NoTime})
					if len(days) > 0 || daily || strings.Contains(normalizeWord(clause), "обед") {
						out.Busy = append(out.Busy, WeeklyBusy{Days: days, From: from, To: min(to, 24*60)})
					}
				case negative && about && f.mark == markTime && f.after: // «без встреч после 16:00», «после 9 ничего не ставь»
					out.Limits = append(out.Limits, Limit{Days: days, NotBefore: NoTime, NotAfter: s.resolve(f.clock, Task{Part: PartEvening})})
				case negative && about && f.mark == markDeadline: // «до 11 не беспокоить»
					out.Limits = append(out.Limits, Limit{Days: days, NotBefore: minute, NotAfter: NoTime})
				case f.mark == markTime && !negative && (len(days) > 0 || daily): // «по вторникам в 18:00 репетитор»
					from := s.resolve(f.clock, Task{Title: clause}) % (24 * 60)
					out.Busy = append(out.Busy, WeeklyBusy{Days: days, From: from, To: min(from+60, 24*60)})
				}
			}
		}
	}
	return out
}

// aboutTasks — заметка о делах и встречах. «Не ем после 18» и «кофе после 4 не пью» расписания не касаются.
func (s *scanner) aboutTasks() bool {
	for k := range s.t {
		if hasStem(s.w(k), []string{"став", "планир", "назнач", "дел", "встреч", "созвон", "звон", "беспоко", "работ", "задач", "ничего", "занят"}) {
			return true
		}
	}
	return false
}

// boundary — время после «раньше»/«позже» без предлога: «не раньше 11», «не позже 21:00».
func (s *scanner) boundary(morning bool) (int, bool) {
	for k := range s.t {
		if w := s.w(k); w == "раньше" || w == "позже" || w == "позднее" {
			if c, next := s.clockAt(k + 1); next > k+1 {
				if morning { // «не раньше 9» — всегда утро
					return c.h*60 + c.m, true
				}
				return s.resolve(c, Task{Part: PartEvening}) % (24*60 + 1), true
			}
		}
	}
	return 0, false
}

func splitClauses(text, seps string) []string {
	rs := []rune(text)
	var out []string
	start := 0
	for i, r := range rs {
		if !strings.ContainsRune(seps, r) {
			continue
		}
		// «18.30» и «1,5» не режем
		if (r == '.' || r == ',') && i > 0 && i+1 < len(rs) && rs[i-1] >= '0' && rs[i-1] <= '9' && rs[i+1] >= '0' && rs[i+1] <= '9' {
			continue
		}
		out = append(out, string(rs[start:i]))
		start = i + 1
	}
	return append(out, string(rs[start:]))
}

// clauseDays — на какие дни недели действует часть заметки. daily — «каждый день», «ежедневно».
func clauseDays(clause string) (days []time.Weekday, daily bool) {
	seen := map[time.Weekday]bool{}
	add := func(ds ...time.Weekday) {
		for _, d := range ds {
			if !seen[d] {
				seen[d] = true
				days = append(days, d)
			}
		}
	}
	toks := tokenize(clause)
	for i, t := range toks {
		switch {
		case t.norm == "будням" || t.norm == "будни" || t.norm == "будние":
			add(workdays...)
		case t.norm == "выходным" || t.norm == "выходные":
			add(weekend...)
		case strings.HasPrefix(t.norm, "ежедневн"):
			daily = true
		case strings.HasPrefix(t.norm, "кажд") && i+1 < len(toks) && toks[i+1].norm == "день":
			daily = true
		default:
			if d, ok := weekdayByDative[t.norm]; ok {
				add(d)
			} else if form, ok := weekdays[t.norm]; ok {
				add(form.day)
			}
		}
	}
	return days, daily
}

// ─── Подсказки для ИИ ──────────────────────────────────────────────────────

var weekdayNames = [...]string{"воскресенье", "понедельник", "вторник", "среда", "четверг", "пятница", "суббота"}

// Calendar — таблица «дата — день недели» на n дней вперёд. Модели ошибаются в днях недели,
// если считают их сами, поэтому считаем мы.
func Calendar(now time.Time, n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		d := now.AddDate(0, 0, i)
		if i > 0 {
			b.WriteString("; ")
		}
		fmt.Fprintf(&b, "%s %s", d.Format(time.DateOnly), weekdayNames[d.Weekday()])
		switch i {
		case 0:
			b.WriteString(" (сегодня)")
		case 1:
			b.WriteString(" (завтра)")
		}
	}
	return b.String()
}

// DateHints — даты, которые разбор нашёл в тексте: «в среду» = 2026-12-30. Передаём их модели как факты.
func DateHints(text string, now time.Time) []string {
	s := newScanner(text, now)
	s.scan()
	s.bareDays()
	s.holidays()
	rs := []rune(text)
	var out []string
	for i := range s.facts {
		f := &s.facts[i]
		if f.mark != markDate || f.to <= f.from {
			continue
		}
		word := string(rs[s.t[f.from].from:s.t[f.to-1].to])
		out = append(out, fmt.Sprintf("«%s» = %s (%s)", word, f.date.Format(time.DateOnly), weekdayNames[f.date.Weekday()]))
	}
	return out
}
