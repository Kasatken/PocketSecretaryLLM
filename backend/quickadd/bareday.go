package quickadd

import (
	"slices"
	"strings"
	"time"
)

// Число без подписи: «отметим 30 новый год», «28 к врачу», «корпоратив 30». Это день месяца, хотя ни «декабря»,
// ни «числа» не сказано. Рядом живут похожие фразы, где число — количество или номер: «купить 30 роз», «автобус 30».
// Различает их грамматика: после количества существительное стоит во множественном числе («30 роз», «30 новых гостей»),
// а после дня месяца — что угодно другое: «30 торт», «30 к врачу», «30 отметим».

type verdict uint8

const (
	notDay verdict = iota // количество, номер или непонятно что: число остаётся в названии
	isDay
	maybeDay // похоже на день, но возможен и час: лучше спросить
)

// bareDays помечает такие числа датами. Работает, только если другого дня во фразе нет.
func (s *scanner) bareDays() {
	if s.hasDate() {
		return
	}
	s.spokenDays()
	if s.hasDate() {
		return
	}
	found, left := false, false
	for k := range s.t {
		n, ok := s.lonelyNumber(k)
		if !ok {
			continue
		}
		if s.pairOfDays(k) { // «30 и 31 дежурство» — два дня одним делом не записать
			s.unsure = true
			return
		}
		switch s.dayVerdict(k, n) {
		case isDay:
			if date, ok := s.dayOfMonth(n); ok {
				s.add(fact{mark: markDate, date: date}, k, 1)
				found = true
			}
		case maybeDay:
			s.unsure = true
			if date, ok := s.dayOfMonth(n); ok && s.asked == nil {
				s.asked = &askedNumber{token: k, date: date}
			}
		case notDay:
			left = left || n > 12 && s.aboutEvent(k) && !s.quantity(k) && !hasStem(s.w(k-1), numberedStems)
		}
	}
	// «28 зал 29 врач» без запятой: один день поняли, а второе такое же число осталось — значит, поняли не всё
	s.unsure = s.unsure || found && left
	slices.SortStableFunc(s.facts, func(a, b fact) int { return a.from - b.from })
}

// spokenDays — «отметим тридцатого новый год», «встречаемся пятого у Пети»: так дни называют вслух и при диктовке.
func (s *scanner) spokenDays() {
	for k := range s.t {
		n, next, neuter, ok := s.dayOrdinal(k)
		if !ok || neuter || s.taken(k) || has(prepositions, s.w(k-1)) || s.counted(next) {
			continue
		}
		// «пятого ребёнка», «второго шанса»: небольшие числа — день, только если рядом событие или «едем»
		if n <= 12 && !s.aboutEvent(k) && !hasStem(s.w(k-1), goingStems) && !hasStem(s.w(next), goingStems) {
			continue
		}
		if date, ok := s.dayOfMonth(n); ok {
			s.add(fact{mark: markDate, date: date}, k, next-k)
			slices.SortStableFunc(s.facts, func(a, b fact) int { return a.from - b.from })
			return
		}
	}
}

// lonelyNumber — свободное число от 1 до 31, которое ни к чему не приклеено: не «30-летие», не «30%», не «№30».
func (s *scanner) lonelyNumber(k int) (n int, ok bool) {
	if k >= len(s.t) { // фразу ещё не дописали: «30 и»
		return 0, false
	}
	t := &s.t[k]
	if t.kind != kindNum || t.mark != markNone || t.num < 1 || t.num > 31 || len(t.raw) > 2 {
		return 0, false
	}
	if s.tight(k) && !s.punct(k-1, "(") || s.tight(k+1) && !s.punct(k+1, ",") && !s.punct(k+1, ".") && !s.punct(k+1, "!") && !s.punct(k+1, ")") {
		return 0, false
	}
	return t.num, !s.decimal(k) && !s.decimal(k-2) && !s.isNum(k-1) && !s.isNum(k+1)
}

func (s *scanner) pairOfDays(k int) bool {
	if s.w(k+1) != "и" && !s.punct(k+1, ",") {
		return false
	}
	n, ok := s.lonelyNumber(k + 2)
	if !ok || n <= s.t[k].num || s.quantity(k+2) || hasStem(s.w(k-1), numberedStems) {
		return false
	}
	// «28 зал, 29 врач» сюда не попадает: между числами есть слово
	return s.opens(k) || s.aboutEvent(k)
}

func (s *scanner) dayVerdict(k, n int) verdict {
	prev, next := s.w(k-1), s.w(k+1)
	numbered := hasStem(prev, numberedStems) && !isVerb(prev) // «автобус 30», но не «заказать 30»
	if has(prepositions, prev) || numbered || isLatin(prev) || s.quantity(k) {
		return notDay
	}
	opens, event := s.opens(k), s.aboutEvent(k)
	task := isVerb(s.firstTitleWord(s.lineAround(k))) // «позвонить Лене 30»
	taking := s.anyBefore(k, takingStems)             // «купить 30», «отдать Пете 30» — может быть и количеством, и суммой
	big := n > 12                                     // меньшие числа в середине фразы чаще количество
	// «ужин 19» — девятнадцатое или семь вечера? Если времени во фразе нет, спрашиваем.
	day := isDay
	if n < 24 && !s.hasTime() {
		day = maybeDay
	}
	switch {
	case k+1 < len(s.t) && (s.t[k+1].mark == markTime || s.t[k+1].mark == markPart || s.t[k+1].mark == markDeadline):
		if opens || event || task { // «врач 28 в 10», «28 вечером матч», «позвонить Лене 30 в 15»
			return isDay
		}
	case s.edge(k + 1): // «корпоратив 30», «позвонить Лене 30»
		switch {
		case opens:
			return notDay
		case taking && big:
			return maybeDay
		case event, task && big && !taking:
			return day
		}
	case has(prepositions, next): // «28 к врачу», «съездить 28 к бабушке» — но не «купить 30 на рынке»
		if opens || hasStem(prev, goingStems) || big && !taking {
			return isDay
		}
	case isVerb(next): // «30 отметим», «28 забрать торт», «мы 30 едем на дачу»
		if opens || hasStem(next, goingStems) {
			return isDay
		}
	case next == "день" && strings.HasPrefix(s.w(k+2), "рожд") && !opens: // «отметим 30 день рождения»: число или тридцатилетие?
		return maybeDay
	case opens: // «30 корпоратив», «28 зал»
		if big || event {
			return s.oneThing(k+1, day)
		}
	case isVerb(prev): // «отметим 30 новый год», «забрать 30 торт»
		switch {
		case taking && big: // «купить 30 торт»
			return maybeDay
		case big || hasStem(prev, goingStems):
			return s.oneThing(k+1, isDay)
		}
	}
	return notDay
}

// oneThing — «30 торт» это день и дело, а «25 работ» — количество, хотя окончания у слов одинаковые.
// Знакомым словам верим, про незнакомое спрашиваем.
func (s *scanner) oneThing(k int, day verdict) verdict {
	w := s.w(k)
	r := []rune(w)
	if len(r) == 0 || strings.ContainsRune("аеиоуыэюяйь", r[len(r)-1]) || hasStem(w, eventStems) || has(eventNames, w) || has(oneOf, w) || has(singularOk, w) {
		return day
	}
	return maybeDay
}

// lineAround — часть фразы вокруг токена k до запятых и переводов строки.
func (s *scanner) lineAround(k int) (from, to int) {
	from, to = k, k+1
	for from > 0 && s.t[from-1].kind != kindBreak && !s.punct(from-1, ",") {
		from--
	}
	for to < len(s.t) && s.t[to].kind != kindBreak && !s.punct(to, ",") {
		to++
	}
	return from, to
}

// anyBefore — перед числом k в этой части фразы есть слово с одной из основ.
func (s *scanner) anyBefore(k int, stems []string) bool {
	from, _ := s.lineAround(k)
	for i := from; i < k; i++ {
		if hasStem(s.w(i), stems) {
			return true
		}
	}
	return false
}

func (s *scanner) hasTime() bool {
	for i := range s.facts {
		if m := s.facts[i].mark; m == markTime || m == markDeadline || m == markPart {
			return true
		}
	}
	return false
}

// opens — число стоит в начале дела; вводные слова и время перед ним не в счёт: «короче 30 корпоратив», «утром 28 к врачу».
func (s *scanner) opens(k int) bool {
	for i := k - 1; ; i-- {
		if s.edge(i) {
			return true
		}
		if !s.taken(i) && !has(leadFillers, s.w(i)) && !has(createVerbs, s.w(i)) {
			return false
		}
	}
}

// quantity — после числа k идёт то, что считают: «30 роз», «2 молока», «30 новых гостей», «5 клиентам».
func (s *scanner) quantity(k int) bool {
	w := s.w(k + 1)
	if w == "" || has(prepositions, w) || isVerb(w) {
		return false
	}
	if s.counted(k+1) || looksPlural(w) && !hasStem(w, eventStems) || has(manyOf, w) {
		return true
	}
	for _, suf := range []string{"ых", "их", "ений", "аний", "ятий", "ций", "фий", "ыми", "ими"} {
		if strings.HasSuffix(w, suf) {
			return true
		}
	}
	// «30 коробок», «15 пачек» — но «30 звонок Лене»
	if (strings.HasSuffix(w, "ок") || strings.HasSuffix(w, "ек")) && !has(singularOk, w) {
		return true
	}
	// «2 молока», «3 книги»: после двух, трёх и четырёх — единственное число родительного падежа
	if n := s.t[k].num; n >= 2 && n <= 4 && !hasStem(w, eventStems) {
		for _, suf := range []string{"а", "я", "ы", "и"} {
			if strings.HasSuffix(w, suf) {
				return true
			}
		}
	}
	return false
}

// aboutEvent — в этой части фразы есть событие, у которого бывает день: «корпоратив», «врач», «новый год».
func (s *scanner) aboutEvent(k int) bool {
	from, to := s.lineAround(k)
	for i := from; i < to; i++ {
		if w := s.w(i); hasStem(w, eventStems) || has(eventNames, w) || strings.HasPrefix(w, "нов") && strings.HasPrefix(s.w(i+1), "год") {
			return true
		}
	}
	return false
}

// holidays — «отметить новый год», «рождество у бабушки», «ёлка в новый год в 20»: день известен и без числа.
// Название праздника остаётся в деле.
func (s *scanner) holidays() {
	if s.hasDate() {
		return
	}
	y, _, _ := s.today.Date()
	for k := range s.t {
		at := k
		var date time.Time
		switch {
		case s.w(k) == "старый" && s.w(k+1) == "новый" && s.w(k+2) == "год":
			date, _ = s.monthDay(13, time.January, 0)
		case s.w(k) == "новый" && s.w(k+1) == "год" && s.w(k-1) != "старый",
			s.w(k) == "нового" && s.w(k+1) == "года" && hasStem(s.w(k-1), []string{"встреч", "празднован"}):
			date = time.Date(y, 12, 31, 0, 0, 0, 0, s.today.Location())
		case s.w(k) == "рождество":
			date, _ = s.monthDay(7, time.January, 0)
		default:
			continue
		}
		prev := s.w(at - 1)
		onto := prev == "на"
		if onto || prev == "в" {
			at--
		}
		first := s.firstTitleWord(0, len(s.t))
		switch {
		case onto && !s.opens(at) && !isInfinitive(first): // «план на новый год», «меню на новый год» — не сам день
			return
		case !onto && prev != "в" && !s.opens(at) && !hasStem(prev, celebrating) && s.w(k) != "нового":
			return // «поздравить с новым годом», «посмотреть фильм новый год»
		}
		s.facts = append(s.facts, fact{mark: markDate, from: at, to: at, date: date, onto: onto})
		slices.SortStableFunc(s.facts, func(a, b fact) int { return a.from - b.from })
		return
	}
}

func isLatin(w string) bool { return w != "" && w[0] < 0x80 }

// isVerb — «отметить», «отметим», «едем», «купим».
func isVerb(w string) bool {
	if isInfinitive(w) || hasStem(w, goingStems) && !hasStem(w, []string{"встреч", "праздник", "праздничн"}) {
		return true
	}
	return len([]rune(w)) >= 4 && !has(notVerbs, w) && (strings.HasSuffix(w, "им") || strings.HasSuffix(w, "ем"))
}
