package quickadd

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// fact — один распознанный признак дела и токены [from, to), из которых он получен.
type fact struct {
	mark     mark
	from, to int

	date time.Time // markDate: полночь дня
	due  bool      // «до пятницы» — крайний срок, а не сам день
	onto bool      // «на пятницу»: для дела — срок («купить билеты на пятницу»), для встречи — сам день
	soft bool      // «на следующей неделе», «на выходных» — день можно двигать вперёд

	clock  clock // markTime / markDeadline
	end    clock // конец диапазона «с 10 до 12»
	hasEnd bool
	after  bool // «после 18:00»
	visit  bool // «к 9»: может быть временем прихода, а не сроком
	vague  bool // «от 10.01 до 12.01»: то ли даты, то ли время
	loose  bool // «10-15» без предлога: может быть и счётом
	exact  bool // час уже посчитан точно («через 2 часа») — не угадывать утро/вечер

	part   Part
	minute int // markDuration, минуты
	allDay bool
}

// clock — время так, как его написал человек; в минуты превращается позже, когда известны дата и контекст.
type clock struct {
	h, m    int
	minutes bool // минуты названы: «7:30», а не «в 7»
	digital bool // записано как на часах: «5:30», а не «в половине шестого»
	zero    bool // ведущий ноль: «07:30» — точно утро
	mer     meridiem
}

type scanner struct {
	t     []token
	now   time.Time
	today time.Time
	facts []fact
	// unsure — во фразе есть число, которое может оказаться и днём, и чем-то ещё
	unsure bool
	asked  *askedNumber // какое именно число уточнить у человека
}

// askedNumber — «ужин 19»: 19-е или семь вечера.
type askedNumber struct {
	token int
	date  time.Time // каким днём оно было бы
}

func newScanner(text string, now time.Time) *scanner {
	y, m, d := now.Date()
	return &scanner{
		t:     tokenize(text),
		now:   now,
		today: time.Date(y, m, d, 0, 0, 0, 0, now.Location()),
		facts: make([]fact, 0, 8),
	}
}

// scan проходит по токенам слева направо; порядок сопоставителей важен:
// более длинные и однозначные конструкции раньше коротких.
func (s *scanner) scan() {
	matchers := []func(int) int{
		s.skipIssued,
		s.matchThrough,
		s.matchRange,
		s.matchAllDay,
		s.matchDate,
		s.matchDuration,
		s.matchClock,
		s.matchPart,
		s.matchPriority,
	}
	for i := 0; i < len(s.t); {
		step := 1
		if s.t[i].kind != kindBreak {
			for _, match := range matchers {
				if n := match(i); n > 0 {
					step = n
					break
				}
			}
		}
		i += step
	}
	s.dropLabels()
}

// skipIssued — «счёт 118 от 22.12», «письмо от 3 декабря»: дата бумаги, а не дела. Остаётся в названии.
func (s *scanner) skipIssued(i int) int {
	if s.w(i) != "от" || s.edge(i-1) || s.taken(i-1) || !s.isNum(i+1) {
		return 0
	}
	_, next := s.numericDate(i+1, "от")
	if next == i+1 || s.w(next) == "до" {
		return 0
	}
	return next - i
}

// dropLabels снимает подписи «дата», «день», «время» перед распознанным: «день 30 декабря время 19 часов ужин» → «Ужин».
func (s *scanner) dropLabels() {
	for k := range s.t {
		w := s.w(k)
		if s.taken(k) || !has(dateLabels, w) && !has(timeLabels, w) {
			continue
		}
		next := k + 1
		if s.punct(next, ":") || s.punct(next, "-") {
			next++
		}
		if !s.taken(next) {
			continue
		}
		if m := s.t[next].mark; has(dateLabels, w) && m == markDate || has(timeLabels, w) && (m == markTime || m == markDeadline) {
			for i := k; i < next; i++ {
				s.t[i].mark = markFiller
			}
		}
	}
}

func (s *scanner) add(f fact, from, n int) int {
	f.from, f.to = from, from+n
	for k := from; k < from+n && k < len(s.t); k++ {
		s.t[k].mark = f.mark
	}
	s.facts = append(s.facts, f)
	return n
}

// ─── Доступ к токенам ──────────────────────────────────────────────────────

// w — нормализованное слово на позиции i или "".
func (s *scanner) w(i int) string {
	if i < 0 || i >= len(s.t) || s.t[i].kind != kindWord {
		return ""
	}
	return s.t[i].norm
}

// prep — предлог на позиции i. «с» в «1с» предлогом не считается.
func (s *scanner) prep(i int) string {
	if s.tight(i) && s.isNum(i-1) {
		return ""
	}
	return s.w(i)
}

func (s *scanner) isNum(i int) bool {
	return i >= 0 && i < len(s.t) && s.t[i].kind == kindNum && s.t[i].num >= 0
}

// tight — токен i стоит вплотную к предыдущему.
func (s *scanner) tight(i int) bool {
	return i > 0 && i < len(s.t) && !s.t[i].gap
}

func (s *scanner) punct(i int, p string) bool {
	return i >= 0 && i < len(s.t) && s.t[i].kind == kindPunct && s.t[i].norm == p
}

// edge — позиция i за границей дела: конец текста, перенос строки или знак препинания.
func (s *scanner) edge(i int) bool {
	return i < 0 || i >= len(s.t) || s.t[i].kind == kindBreak || s.t[i].kind == kindPunct
}

// taken — токен i уже распознан как дата/время/длительность.
func (s *scanner) taken(i int) bool {
	return i >= 0 && i < len(s.t) && s.t[i].mark != markNone
}

// dot пропускает точку сокращения: «пн.», «мин.», «дек.».
func (s *scanner) dot(i int) int {
	if s.punct(i, ".") && s.tight(i) {
		return i + 1
	}
	return i
}

// ─── Числа ─────────────────────────────────────────────────────────────────

// number читает «15», «пять», «двадцать пять». Возвращает значение и позицию после числа.
func (s *scanner) number(i int) (v, next int, ok bool) {
	if s.isNum(i) {
		return s.t[i].num, i + 1, true
	}
	w := s.w(i)
	if w == "" {
		return 0, i, false
	}
	n, found := cardinals[w]
	if !found {
		return 0, i, false
	}
	if n >= 20 && n%10 == 0 {
		if u, ok := cardinals[s.w(i+1)]; ok && u >= 1 && u <= 9 {
			return n + u, i + 2, true
		}
	}
	return n, i + 1, true
}

// ordinal читает «третьего», «двадцать пятого».
func (s *scanner) ordinal(i int) (v, next int, ok bool) {
	w := s.w(i)
	if n, found := ordinals[w]; found {
		return n, i + 1, true
	}
	if tens, found := cardinals[w]; found && (tens == 20 || tens == 30) {
		if u, ok := ordinals[s.w(i+1)]; ok && u >= 1 && u <= 9 {
			return tens + u, i + 2, true
		}
	}
	return 0, i, false
}

// dayOrdinal — число месяца словом: «тридцатого», «тридцатое», «двадцать пятое». neuter — средний род.
func (s *scanner) dayOrdinal(i int) (v, next int, neuter, ok bool) {
	if v, next, ok = s.ordinal(i); ok {
		return v, next, false, true
	}
	if n, found := neuterOrdinals[s.w(i)]; found {
		return n, i + 1, true, true
	}
	if tens := cardinals[s.w(i)]; tens == 20 || tens == 30 {
		if u, found := neuterOrdinals[s.w(i+1)]; found && u <= 9 {
			return tens + u, i + 2, true, true
		}
	}
	return 0, i, false, false
}

// timeAhead — с позиции k начинается время: «в 19», «19:00», «на 19 часов».
func (s *scanner) timeAhead(k int) bool {
	switch s.w(k) {
	case "ровно", "примерно", "где":
		return true
	case "в", "во", "на", "с", "к", "до", "после":
		c, end := s.clockAt(k + 1)
		return end > k+1 && (!c.bare() || !s.counted(end))
	}
	c, end := s.clockAt(k)
	return end > k && (!c.bare() || has(hourWords, s.w(end-1)))
}

// ─── Относительные сроки: «через 2 часа», «через неделю» ───────────────────

func (s *scanner) matchThrough(i int) int {
	j := i
	// «дня через три», «часа через два»
	if w := s.w(i); (has(dayWords, w) || has(weekWords, w) || has(hourWords, w) || has(minuteWords, w)) && s.w(i+1) == "через" {
		if n, next, ok := s.number(i + 2); ok {
			return s.addThrough(i, next-i, n, w)
		}
		return 0
	}
	if s.w(j) == "ровно" || s.w(j) == "примерно" {
		j++
	}
	if s.w(j) != "через" {
		return 0
	}
	n := s.matchThroughAt(i, j+1)
	if n > 0 {
		switch s.w(i + n) {
		case "после", "до", "перед", "от": // «через 15 минут после обеда» — отсчёт не от «сейчас»
			s.undo(i, n)
			return 0
		}
	}
	return n
}

// undo снимает только что поставленные факты с токенов [i, i+n).
func (s *scanner) undo(i, n int) {
	for len(s.facts) > 0 && s.facts[len(s.facts)-1].from >= i {
		s.facts = s.facts[:len(s.facts)-1]
	}
	for k := i; k < i+n; k++ {
		s.t[k].mark = markNone
	}
}

// matchThroughAt разбирает «2 часа», «полчаса», «неделю» после «через»; i — начало всей конструкции.
func (s *scanner) matchThroughAt(i, j int) int {
	switch s.w(j) {
	case "полчаса", "полчасика":
		return s.addAt(i, j+1-i, 30*time.Minute)
	case "пол":
		if has(hourWords, s.w(j+1)) {
			return s.addAt(i, j+2-i, 30*time.Minute)
		}
		return 0
	case "полтора", "полутора":
		if has(hourWords, s.w(j+1)) {
			return s.addAt(i, j+2-i, 90*time.Minute)
		}
		return 0
	}
	n, next := 1, j
	if v, nx, ok := s.number(j); ok {
		n, next = v, nx
		// «через 1,5 часа»
		if s.isNum(j) && (s.punct(nx, ",") || s.punct(nx, ".")) && s.tight(nx) && s.isNum(nx+1) && s.tight(nx+1) &&
			len(s.t[nx+1].raw) == 1 && has(hourWords, s.w(nx+2)) {
			return s.addAt(i, nx+3-i, time.Duration(n*60+s.t[nx+1].num*6)*time.Minute)
		}
	}
	unit := s.w(next)
	if next == j && has(dayWords, unit) {
		return 0 // «через день» — и «послезавтра», и «раз в два дня»
	}
	if has(hourWords, unit) {
		end := s.dot(next + 1)
		d := time.Duration(n) * time.Hour
		// «через 2 часа 15 минут»
		k := end
		if s.w(k) == "и" {
			k++
		}
		if m, nx, ok := s.number(k); ok && has(minuteWords, s.w(nx)) {
			return s.addAt(i, s.dot(nx+1)-i, d+time.Duration(m)*time.Minute)
		}
		return s.addAt(i, end-i, d)
	}
	return s.addThrough(i, next+1-i, n, unit)
}

func (s *scanner) addThrough(i, tokens, n int, unit string) int {
	if n < 0 || n > 400 {
		return 0
	}
	switch {
	case has(minuteWords, unit):
		return s.addAt(i, s.dot(i+tokens)-i, time.Duration(n)*time.Minute)
	case has(hourWords, unit):
		return s.addAt(i, tokens, time.Duration(n)*time.Hour)
	case has(dayWords, unit):
		return s.add(fact{mark: markDate, date: s.today.AddDate(0, 0, n)}, i, tokens)
	case has(weekWords, unit):
		return s.add(fact{mark: markDate, date: s.today.AddDate(0, 0, 7*n)}, i, tokens)
	case has(monthWords, unit):
		return s.add(fact{mark: markDate, date: addMonths(s.today, n)}, i, tokens)
	}
	return 0
}

// addAt — точный момент «сейчас + d», округлённый до 5 минут вверх.
func (s *scanner) addAt(i, tokens int, d time.Duration) int {
	at := s.now.Add(d)
	if r := at.Minute() % 5; r != 0 || at.Second() > 0 {
		at = at.Add(time.Duration(5-r) * time.Minute)
		if r == 0 {
			at = at.Add(-5 * time.Minute)
		}
	}
	y, m, day := at.Date()
	date := time.Date(y, m, day, 0, 0, 0, 0, s.now.Location())
	s.facts = append(s.facts, fact{mark: markDate, from: i, to: i, date: date})
	return s.add(fact{mark: markTime, exact: true, clock: clock{h: at.Hour(), m: at.Minute(), minutes: true}}, i, tokens)
}

// addMonths — тот же день через n месяцев; 31 января + 1 месяц = 28 (29) февраля, а не март.
func addMonths(d time.Time, n int) time.Time {
	y, m, day := d.Date()
	first := time.Date(y, m+time.Month(n), 1, 0, 0, 0, 0, d.Location())
	last := first.AddDate(0, 1, -1).Day()
	if day > last {
		day = last
	}
	return time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, d.Location())
}

// ─── Даты ──────────────────────────────────────────────────────────────────

func (s *scanner) matchDate(i int) int {
	j := i
	prep := s.prep(i)
	if w := s.w(i + 1); prep == "не" && (w == "позже" || w == "позднее") {
		j, prep = i+1, "до"
	}
	switch prep {
	case "в", "во", "на", "к", "ко", "до", "с", "со", "от":
		j++
	case "":
		if s.t[i].kind != kindNum {
			return 0
		}
	default:
		prep = ""
	}
	f, next := s.dateExpr(j, prep)
	if next == j {
		return 0
	}
	f.mark = markDate
	switch prep {
	case "до", "к", "ко":
		f.due = true
	case "на":
		f.onto = !f.soft // «на выходных» — это когда, а не к какому сроку
	}
	return s.add(f, i, next-i)
}

// dateExpr разбирает дату с позиции j; next == j — даты нет.
func (s *scanner) dateExpr(j int, prep string) (f fact, next int) {
	if s.t == nil || j >= len(s.t) {
		return f, j
	}
	if s.isNum(j) {
		if date, end, ok := s.dashedDate(j); ok {
			return fact{date: date}, end
		}
		return s.numericDate(j, prep)
	}
	w := s.w(j)
	switch fixTypo(w) {
	case "сегодня":
		return fact{date: s.today}, j + 1
	case "завтра":
		return fact{date: s.today.AddDate(0, 0, 1)}, j + 1
	case "послезавтра":
		return fact{date: s.today.AddDate(0, 0, 2)}, j + 1
	}
	switch w {
	case "сейчас":
		if prep == "" {
			at := s.now.Add(5 * time.Minute)
			f.date = s.today
			s.facts = append(s.facts, fact{mark: markTime, from: j, to: j, exact: true,
				clock: clock{h: at.Hour(), m: at.Minute() - at.Minute()%5, minutes: true}})
			return f, j + 1
		}
	case "после":
		if s.w(j+1) == "завтра" {
			return fact{date: s.today.AddDate(0, 0, 2)}, j + 2
		}
	case "сегодняшний", "сегодняшнего", "сегодняшнему":
		if has(dayWords, s.w(j+1)) || s.w(j+1) == "дню" {
			return fact{date: s.today}, j + 2
		}
	case "завтрашний", "завтрашнего", "завтрашнему":
		if has(dayWords, s.w(j+1)) || s.w(j+1) == "дню" {
			return fact{date: s.today.AddDate(0, 0, 1)}, j + 2
		}
	case "конца", "концу", "конец":
		if prep == "до" || prep == "к" || prep == "ко" {
			switch s.w(j + 1) {
			case "недели":
				return fact{date: s.monday().AddDate(0, 0, 6)}, j + 2
			case "месяца":
				y, m, _ := s.today.Date()
				return fact{date: time.Date(y, m+1, 0, 0, 0, 0, 0, s.today.Location())}, j + 2
			case "года":
				return fact{date: time.Date(s.today.Year(), 12, 31, 0, 0, 0, 0, s.today.Location())}, j + 2
			case "дня":
				return fact{date: s.today}, j + 2
			}
		}
	case "последний", "последнего", "последнему":
		if s.w(j+1) == "день" || s.w(j+1) == "дня" || s.w(j+1) == "дню" {
			y, m, _ := s.today.Date()
			switch s.w(j + 2) {
			case "месяца":
				return fact{date: time.Date(y, m+1, 0, 0, 0, 0, 0, s.today.Location())}, j + 3
			case "года":
				return fact{date: time.Date(y, 12, 31, 0, 0, 0, 0, s.today.Location())}, j + 3
			}
		}
	case "нового", "новому":
		if (prep == "до" || prep == "к") && (s.w(j+1) == "года" || s.w(j+1) == "году") {
			return fact{date: time.Date(s.today.Year(), 12, 31, 0, 0, 0, 0, s.today.Location())}, j + 2
		}
	}

	// «в следующую среду», «в эти выходные», «на следующей неделе»
	mod, k := "", j
	switch {
	case hasStem(w, []string{"следующ", "след"}) && w != "следом" && w != "следить":
		mod, k = "next", j+1
	case w == "эту" || w == "этот" || w == "это" || w == "этой" || w == "эти" || w == "этих" || hasStem(w, []string{"ближайш"}):
		mod, k = "this", j+1
	}
	switch s.w(k) {
	case "неделе", "неделю", "недели":
		if mod == "next" {
			return fact{date: s.monday().AddDate(0, 0, 7), soft: true}, k + 1
		}
		if (mod == "this" && prep == "на") || (mod == "" && prep == "на" && s.w(k) == "неделе") {
			return fact{date: s.today, soft: true}, k + 1
		}
	case "выходных", "выходные", "выхах", "выхи":
		if prep != "" || mod != "" {
			sat := s.weekday(time.Saturday, "this")
			if mod == "next" {
				sat = s.monday().AddDate(0, 0, 12)
			} else if s.today.Weekday() == time.Sunday {
				sat = s.today
			}
			return fact{date: sat, soft: true}, k + 1
		}
	}
	if wd, ok := s.weekdayForm(k, prep, mod); ok {
		day, end := s.weekday(wd, mod), s.dot(k+1)
		if s.isNum(end) && s.t[end].num == day.Day() && len(s.t[end].raw) <= 2 && !s.punct(end+1, ":") && monthOf(s.w(end+1)) == 0 {
			end = s.ordinalSuffix(end + 1) // «во вторник 29», «в среду 30-го числа»
			if has(numeralDay, s.w(end)) {
				end++
			}
		}
		return fact{date: day}, end
	}
	if mod != "" {
		return f, j
	}

	// «первого января», «двадцать пятого числа»
	if d, nx, neuter, ok := s.dayOrdinal(j); ok {
		if m := monthOf(s.w(nx)); m != 0 {
			if date, ok := s.monthDay(d, m, 0); ok {
				return fact{date: date}, nx + 1
			}
		}
		if has(numeralDay, s.w(nx)) {
			if date, ok := s.dayOfMonth(d); ok {
				return fact{date: date}, nx + 1
			}
		}
		// «двадцать девятого зубной»: до двенадцатого так же звучит час или «первого ребёнка», поэтому только позже
		if (neuter && prep == "на" || d > 12) && !s.counted(nx) && (s.edge(j-1) || s.edge(nx) || s.timeAhead(nx) || neuter && prep == "на" && d > 12) {
			if date, ok := s.dayOfMonth(d); ok {
				return fact{date: date}, nx
			}
		}
	}
	return f, j
}

// dashedDate — «2026-12-30» и «30-12-2026»: год обязателен, иначе это диапазон или номер.
func (s *scanner) dashedDate(j int) (date time.Time, next int, ok bool) {
	if !s.punct(j+1, "-") || !s.isNum(j+2) || !s.punct(j+3, "-") || !s.isNum(j+4) || !s.tight(j+1) || !s.tight(j+2) || !s.tight(j+3) || !s.tight(j+4) {
		return date, j, false
	}
	y, m, d := j, j+2, j+4
	if len(s.t[j].raw) != 4 {
		y, d = d, y
	}
	if len(s.t[y].raw) != 4 || len(s.t[m].raw) != 2 || len(s.t[d].raw) > 2 || s.t[y].num < 2000 || s.t[y].num > 2199 || s.t[m].num < 1 || s.t[m].num > 12 {
		return date, j, false
	}
	date, ok = s.monthDay(s.t[d].num, time.Month(s.t[m].num), s.t[y].num)
	return date, j + 5, ok
}

// weekdayForm проверяет, что слово на позиции k действительно про день недели:
// «в среду» — да, «настроить среду разработки» — нет.
func (s *scanner) weekdayForm(k int, prep, mod string) (time.Weekday, bool) {
	w := s.w(k)
	form, ok := weekdays[w]
	if !ok {
		form, ok = weekdays[fixTypo(w)]
	}
	if !ok {
		return 0, false
	}
	standalone := s.edge(k-1) || s.taken(k-1) || s.edge(k+1) || s.timeAhead(k+1) || s.isNum(k+1) && monthOf(s.w(s.ordinalSuffix(k+2))) != 0
	switch form.c {
	case caseAbbrev:
		return form.day, true
	case caseAcc:
		return form.day, prep == "в" || prep == "во" || prep == "на" || mod != "" || standalone
	case caseNom:
		return form.day, prep == "в" || prep == "во" || prep == "на" || mod != "" || standalone
	case caseGen:
		return form.day, prep == "до" || prep == "с" || prep == "со" || prep == "от"
	case caseDat:
		return form.day, prep == "к" || prep == "ко"
	}
	return 0, false
}

// numericDate — «27 декабря», «27.12», «25/12/2026», «5-го числа».
func (s *scanner) numericDate(j int, prep string) (fact, int) {
	none := fact{}
	d := s.t[j].num
	if d < 1 || d > 31 || len(s.t[j].raw) > 2 {
		return none, j
	}
	k := j + 1

	// «27 декабря [2026 [года]]», «27-го декабря»
	suffixed := false
	if nx := s.ordinalSuffix(k); nx > k {
		k, suffixed = nx, true
	}
	if m := monthOf(s.w(k)); m != 0 {
		if w := s.w(j - 1); (w == "на" || w == "к") && hasStem(s.w(j-2), giftStems) &&
			(d == 8 && m == 3 || d == 23 && m == 2 || d == 14 && m == 2) {
			return none, j // «подарок на 8 марта»
		}
		end := s.dot(k + 1)
		year := 0
		if s.isNum(end) && s.t[end].num >= 2000 && s.t[end].num < 2200 {
			year = s.t[end].num
			end++
			if w := s.w(end); w == "года" || w == "г" {
				end = s.dot(end + 1)
			}
		}
		if date, ok := s.monthDay(d, m, year); ok {
			return fact{date: date}, end
		}
		return none, j
	}
	if has(numeralDay, s.w(k)) {
		if date, ok := s.dayOfMonth(d); ok {
			return fact{date: date}, k + 1
		}
	}
	if suffixed {
		// «5-го сдать анализы», «маникюр 26го в 12» — да, «у 5-го подъезда» — нет.
		next := s.w(k)
		_, _, timeNext := s.number(k + 1)
		timeNext = (timeNext || s.w(k+1) == "час" || s.w(k+1) == "пол") && (next == "в" || next == "с" || next == "к" || next == "до")
		timeNext = timeNext || s.isNum(k) && s.punct(k+1, ":") // «30го 22:40»
		starts := prep == "" && s.edge(j-1) && !s.counted(k)   // «28-го стоматолог в 10»
		// «на 30-е», «к 30-му»: после предлога это число месяца, если дальше не то, что считают («на 5-е место»)
		named := !s.counted(k) && (prep != "" && (d > 12 || s.timeAhead(k)) || s.taken(j-1))
		if s.edge(k) || timeNext || starts || named || s.timeAhead(k) || (isInfinitive(next) && !s.counted(k)) {
			if date, ok := s.dayOfMonth(d); ok {
				return fact{date: date}, k
			}
		}
		return none, j
	}

	// «31 в 20:00 корпоратив»: число в начале фразы, а сразу за ним — время
	if prep == "" && s.edge(j-1) && s.w(k) == "в" {
		if c, end := s.clockAt(k + 1); end > k+1 && (c.minutes || c.mer != merNone || !s.counted(end) && !looksPlural(s.w(end))) {
			if date, ok := s.dayOfMonth(d); ok {
				return fact{date: date}, k
			}
		}
	}

	// «27.12», «27.12.2026», «27/12»
	sep := ""
	if s.punct(k, ".") {
		sep = "."
	} else if s.punct(k, "/") {
		sep = "/"
	}
	if sep == "" || !s.tight(k) || !s.isNum(k+1) || !s.tight(k+1) || len(s.t[k+1].raw) != 2 {
		return none, j
	}
	if prep == "в" || prep == "во" { // «в 10.12» — это время
		return none, j
	}
	m := s.t[k+1].num
	if m < 1 || m > 12 {
		return none, j
	}
	if hasStem(s.w(j-1), versionStems) {
		return none, j // «релиз 2.10»
	}
	end := k + 2
	year := 0
	if s.punct(end, sep) && s.tight(end) && s.isNum(end+1) && s.tight(end+1) {
		switch y := s.t[end+1]; len(y.raw) {
		case 4:
			year = y.num
			end += 2
		case 2:
			year = 2000 + y.num
			end += 2
		}
	}
	if date, ok := s.monthDay(d, time.Month(m), year); ok {
		return fact{date: date}, end
	}
	return none, j
}

// decimal — «10,5», «2.1»: на позиции k дробь или версия, а не час.
func (s *scanner) decimal(k int) bool {
	return s.isNum(k) && (s.punct(k+1, ",") || s.punct(k+1, ".")) && s.tight(k+1) && s.isNum(k+2) && s.tight(k+2)
}

// dated — токен k принадлежит дате.
func (s *scanner) dated(k int) bool {
	return k >= 0 && k < len(s.t) && s.t[k].mark == markDate
}

// ordinalSuffix — «-го», «го», «-е», «-му» сразу после числа.
func (s *scanner) ordinalSuffix(k int) int {
	n := k
	if s.punct(n, "-") && s.tight(n) {
		n++
	}
	switch s.w(n) {
	case "го", "ого", "е", "ое", "му", "ому", "м":
		if s.tight(n) {
			return n + 1
		}
	}
	return k
}

func (s *scanner) monday() time.Time {
	return s.today.AddDate(0, 0, 1-isoWeekday(s.today.Weekday()))
}

func isoWeekday(d time.Weekday) int {
	if d == time.Sunday {
		return 7
	}
	return int(d)
}

func (s *scanner) weekday(d time.Weekday, mod string) time.Time {
	target := isoWeekday(d)
	if mod == "next" {
		return s.monday().AddDate(0, 0, 6+target)
	}
	diff := (target - isoWeekday(s.today.Weekday()) + 7) % 7
	if diff == 0 && mod != "this" {
		diff = 7
	}
	return s.today.AddDate(0, 0, diff)
}

// monthDay — ближайшее такое число; прошедшее в этом году переносится на следующий.
func (s *scanner) monthDay(day int, m time.Month, year int) (time.Time, bool) {
	if year != 0 {
		d := time.Date(year, m, day, 0, 0, 0, 0, s.today.Location())
		return d, d.Day() == day
	}
	for y := s.today.Year(); y <= s.today.Year()+4; y++ {
		d := time.Date(y, m, day, 0, 0, 0, 0, s.today.Location())
		if d.Day() == day && !d.Before(s.today) {
			return d, true
		}
	}
	return time.Time{}, false
}

func (s *scanner) dayOfMonth(day int) (time.Time, bool) {
	if day < 1 || day > 31 {
		return time.Time{}, false
	}
	y, m, _ := s.today.Date()
	for k := 0; k < 12; k++ {
		d := time.Date(y, m+time.Month(k), day, 0, 0, 0, 0, s.today.Location())
		if d.Day() == day && !d.Before(s.today) {
			return d, true
		}
	}
	return time.Time{}, false
}

// ─── Время ─────────────────────────────────────────────────────────────────

// clockAt разбирает время с позиции i; next == i — времени нет.
func (s *scanner) clockAt(i int) (c clock, next int) {
	switch s.w(i) {
	case "полдень", "полудню", "полудня", "полдня":
		return clock{h: 12, minutes: true, zero: true}, i + 1
	case "полночь", "полуночи":
		return clock{h: 24, minutes: true, zero: true}, i + 1
	case "час":
		c = clock{h: 1}
		return s.withMeridiem(c, i+1)
	case "половине", "половину", "половина":
		if o, nx, ok := s.ordinal(i + 1); ok && o <= 12 {
			return s.withMeridiem(halfPast(o), nx)
		}
		return c, i
	case "пол":
		k := i + 1
		if s.punct(k, "-") {
			k++
		}
		if o, nx, ok := s.ordinal(k); ok && o <= 12 {
			return s.withMeridiem(halfPast(o), nx)
		}
		// «в пол 9» — но не «покрасить пол 2 раза»
		if w := s.w(i - 1); (w == "в" || w == "к" || w == "до" || w == "после") && s.isNum(k) && s.t[k].num >= 1 && s.t[k].num <= 12 && !s.counted(k+1) {
			return s.withMeridiem(halfPast(s.t[k].num), k+1)
		}
		return c, i
	case "четверть":
		if o, nx, ok := s.ordinal(i + 1); ok && o <= 12 {
			return s.withMeridiem(clock{h: prevHour(o), m: 15, minutes: true}, nx)
		}
		return c, i
	case "без":
		return s.clockMinus(i)
	}
	if w := s.w(i); len(w) > len("пол") && w[:len("пол")] == "пол" {
		if o, ok := ordinals[w[len("пол"):]]; ok && o <= 12 {
			return s.withMeridiem(halfPast(o), i+1)
		}
	}

	h, k, ok := s.number(i)
	if !ok || h > 24 {
		return c, i
	}
	digits := s.isNum(i)
	if digits && len(s.t[i].raw) > 2 {
		return c, i
	}
	c.h = h
	c.zero = digits && len(s.t[i].raw) == 2 && s.t[i].raw[0] == '0'

	// «15:00», «15.30»
	if digits && (s.punct(k, ":") || s.punct(k, ".") || s.dashClock(i, k)) && s.tight(k) && s.isNum(k+1) && s.tight(k+1) &&
		len(s.t[k+1].raw) == 2 && s.t[k+1].num < 60 && (h < 24 || s.t[k+1].num == 0) {
		c.m, c.minutes, c.digital = s.t[k+1].num, true, true
		return s.withMeridiem(c, k+2)
	}
	// Буква вплотную к числу («1с», «3d», «5-й») — это не час.
	if digits && k < len(s.t) && s.tight(k) {
		if _, mer := meridiems[s.w(k)]; s.t[k].kind == kindWord && !has(hourWords, s.w(k)) && !mer { // «7утра» — час
			return clock{}, i
		}
		if s.punct(k, "-") && s.t[min(k+1, len(s.t)-1)].kind == kindWord && s.tight(k+1) && !isMeridiemOrPrep(s.w(k+1)) {
			return clock{}, i
		}
	}
	// «десять минут шестого»
	if has(minuteWords, s.w(k)) && h < 60 {
		if o, nx, ok := s.ordinal(k + 1); ok && o <= 12 {
			return s.withMeridiem(clock{h: prevHour(o), m: h, minutes: true}, nx)
		}
		return clock{}, i
	}
	if has(hourWords, s.w(k)) {
		k = s.dot(k + 1)
		// «в 15 ч 30 мин», «в 15 часов 30 минут», «в 15ч30»
		if m, nx, ok := s.number(k); ok && m < 60 && (has(minuteWords, s.w(nx)) || (s.isNum(k) && s.tight(k))) {
			c.m, c.minutes = m, true
			if has(minuteWords, s.w(nx)) || s.w(nx) == "м" && s.tight(nx) {
				nx = s.dot(nx + 1)
			}
			return s.withMeridiem(c, nx)
		}
		return s.withMeridiem(c, k)
	}
	// «в 15 30», «в девять тридцать»
	if m, nx, ok := s.number(k); ok && m < 60 && m%5 == 0 && !has(minuteWords, s.w(nx)) && !has(hourWords, s.w(nx)) {
		twoDigits := s.isNum(k) && len(s.t[k].raw) == 2 && digits
		spoken := !digits && !s.isNum(k) && m >= 10
		if (twoDigits || spoken) && !s.startsDate(k) && !s.isNum(i-1) && !s.counted(nx) && !s.punct(nx, ":") && !s.punct(nx, ".") {
			c.m, c.minutes = m, true
			return s.withMeridiem(c, nx)
		}
	}
	return s.withMeridiem(c, k)
}

// dashClock — «16-00», «в 9-30»: дефис вместо двоеточия. «Билеты 1-40» — это номера.
func (s *scanner) dashClock(i, k int) bool {
	if !s.punct(k, "-") || !s.isNum(k+1) || s.punct(k+2, "-") && s.tight(k+2) { // «артикул 12-30-45»
		return false
	}
	m := s.t[k+1].num
	if m != 0 && m <= 24 {
		return false
	}
	return s.edge(i-1) || s.taken(i-1) || has(prepositions, s.w(i-1)) || len(s.t[i].raw) == 2 && m%15 == 0
}

// startsDate — число на позиции k открывает дату: «в 19 30-го декабря», «в 19 30/12», «в 19 30 числа».
func (s *scanner) startsDate(k int) bool {
	nx := s.ordinalSuffix(k + 1)
	return nx > k+1 || monthOf(s.w(nx)) != 0 || has(numeralDay, s.w(nx)) || s.punct(nx, "/") && s.tight(nx)
}

func isMeridiemOrPrep(w string) bool {
	_, ok := meridiems[w]
	return ok || w == "до"
}

// clockMinus — «без четверти шесть», «без десяти девять».
func (s *scanner) clockMinus(i int) (clock, int) {
	k := i + 1
	minus := 0
	if s.w(k) == "четверти" {
		minus = 15
		k++
	} else if m, nx, ok := s.number(k); ok && m >= 1 && m < 60 {
		// «без двадцати три» — это 20 минут и 3 часа, а не 23
		if nx == k+2 && s.edgeOfHour(nx) {
			m, nx = m-m%10, k+1
		}
		minus = m
		k = nx
		if has(minuteWords, s.w(k)) {
			k++
		}
	} else {
		return clock{}, i
	}
	h := 0
	if s.w(k) == "час" {
		h, k = 1, k+1
	} else if v, nx, ok := s.number(k); ok && v >= 1 && v <= 24 {
		h, k = v, nx
	} else {
		return clock{}, i
	}
	return s.withMeridiem(clock{h: prevHour(h), m: 60 - minus, minutes: true}, k)
}

// edgeOfHour — после составного числа нет отдельного часа: «без двадцати три [забрать…]».
func (s *scanner) edgeOfHour(k int) bool {
	if s.w(k) == "час" || has(minuteWords, s.w(k)) {
		return false
	}
	_, _, ok := s.number(k)
	return !ok
}

func halfPast(ord int) clock { return clock{h: prevHour(ord), m: 30, minutes: true} }

func prevHour(h int) int {
	if h == 1 {
		return 12
	}
	return h - 1
}

func (s *scanner) withMeridiem(c clock, k int) (clock, int) {
	if m, ok := meridiems[s.w(k)]; ok {
		c.mer = m
		return c, k + 1
	}
	return c, k
}

// counted — на позиции k стоит исчисляемое слово: «в 2 этапа», «до 10 слайдов».
func (s *scanner) counted(k int) bool {
	w := s.w(k)
	return w != "" && !has(notCounted, w) && hasStem(w, countedStems) && !isInfinitive(w)
}

// bare — время записано одним числом без «часов», минут и «утра/вечера».
func (c clock) bare() bool { return !c.minutes && c.mer == merNone }

// matchRange — «с 10 до 12», «10:00–11:30», «10-12».
func (s *scanner) matchRange(i int) int {
	if w := s.prep(i); w == "с" || w == "со" || w == "от" {
		a, k := s.clockAt(i + 1)
		if k == i+1 {
			return 0
		}
		if s.w(k) != "до" && s.w(k) != "по" && !s.punct(k, "-") {
			if a.bare() && (s.counted(k) || looksPlural(s.w(k)) || monthOf(s.w(k)) != 0) {
				return 0
			}
			return s.add(fact{mark: markTime, clock: a}, i, k-i) // «с 9 утра уборка»
		}
		b, end := s.clockAt(k + 1)
		if end == k+1 || s.w(k) == "по" && a.bare() && b.bare() || monthOf(s.w(end)) != 0 || (b.bare() && s.counted(end)) || s.w(end) == "числа" {
			return 0
		}
		return s.add(fact{mark: markTime, clock: a, end: b, hasEnd: true, vague: s.likeDate(i+1, a) && s.likeDate(k+1, b)}, i, end-i)
	}

	a, k := s.clockAt(i)
	if k == i || !s.punct(k, "-") {
		return 0
	}
	b, end := s.clockAt(k + 1)
	if end == k+1 || monthOf(s.w(end)) != 0 || has(minuteWords, s.w(end)) || has(hourWords, s.w(end)) {
		return 0
	}
	if a.bare() && b.bare() {
		// Голое «10-12» похоже на время, только если стоит на краю или рядом с датой и не считает предметы.
		near := s.edge(i-1) || s.taken(i-1) || s.edge(end) || s.w(i-1) == "в"
		if !near || !s.isNum(i) || s.counted(end) || a.h >= b.h && b.h > 12 || b.h > 24 || s.t[i].gap != true {
			return 0
		}
		if !s.edge(end) && s.w(end) != "" && looksPlural(s.w(end)) {
			return 0
		}
	}
	from := i
	if s.w(i-1) == "в" && !s.taken(i-1) {
		from = i - 1
	}
	loose := a.bare() && b.bare() && from == i && !s.taken(i-1)
	return s.add(fact{mark: markTime, clock: a, end: b, hasEnd: true, loose: loose}, from, end-from)
}

// likeDate — время через точку, похожее на число и месяц: «10.01».
func (s *scanner) likeDate(i int, c clock) bool {
	return c.digital && s.punct(i+1, ".") && c.m >= 1 && c.m <= 12
}

// looksPlural — «яиц», «слайдов», «людей»: вероятный счётный родительный множественного.
func looksPlural(w string) bool {
	for _, suf := range []string{"ов", "ев", "ей", "иц", "ах", "ях", "ам", "ям", "ами", "ями"} {
		if strings.HasSuffix(w, suf) && len(w) > len(suf)+2 {
			return true
		}
	}
	return false
}

func (s *scanner) matchClock(i int) int {
	j := s.skipApprox(i)
	// «часов в 5», «часиков в семь»
	if has(hourWords, s.w(j)) && s.w(j+1) == "в" {
		if c, k := s.clockAt(j + 2); k > j+2 {
			return s.add(fact{mark: markTime, clock: c}, i, k-i)
		}
	}
	f := fact{mark: markTime}
	prep := s.w(j)
	switch prep {
	case "в", "во":
	case "к", "ко", "до":
		f.mark, f.visit = markDeadline, prep != "до"
	case "не":
		if w := s.w(j + 1); w == "позже" || w == "позднее" {
			f.mark = markDeadline
			j++
		} else {
			return 0
		}
	case "после":
		f.after = true
	case "на":
	default:
		return s.bareClock(i, j)
	}
	c, k := s.clockAt(j + 1)
	if k == j+1 {
		return 0
	}
	if monthOf(s.w(k)) != 0 || c.bare() && s.punct(k, "-") && s.isNum(k+1) ||
		prep == "на" && s.isNum(j+1) && k == j+3 && (c.mer == merDay || c.mer == merNight) {
		return 0
	}
	if c.bare() {
		if s.decimal(j+1) || prep == "в" && (strings.HasPrefix(s.w(j+1), "одн") || s.w(j+1) == "один") {
			return 0 // «в 1,5 раза», «собрать в один файл»
		}
		if prep == "в" && c.h == 1 && s.isNum(j-1) && s.isNum(j+1) {
			return 0 // «шампунь 2 в 1»
		}
		if s.w(j+1) == "час" && (prep == "до" || prep == "на") {
			return 0 // «на час» — длительность
		}
		hourNamed := has(hourWords, s.w(k-1))
		if !hourNamed && (s.counted(k) || looksPlural(s.w(k))) {
			return 0
		}
		if prep == "на" && !(hourNamed && c.h >= 13) && !(s.dated(j-1) && (c.h >= 13 || c.h >= 9 && s.edge(k)) && c.h < 24) {
			return 0 // «на 5 человек», «на 2 часа» — но «на завтра на 10» и «завтра на 14 записана» — это время
		}
		if s.w(j+1) == "час" && s.w(k) == "пик" {
			return 0
		}
	}
	f.clock = c
	return s.add(f, i, k-i)
}

var approxWords = set("ровно", "примерно", "приблизительно", "около", "строго")

// skipApprox пропускает «примерно», «ровно», «где-то» перед временем.
func (s *scanner) skipApprox(j int) int {
	for {
		switch {
		case has(approxWords, s.w(j)):
			j++
		case s.w(j) == "где" && s.punct(j+1, "-") && s.w(j+2) == "то":
			j += 3
		default:
			return j
		}
	}
}

// bareClock — время без предлога: «15:00 созвон», «завтра 9 утра», «созвон завтра 15».
func (s *scanner) bareClock(i, j int) int {
	if s.t[j].kind == kindPunct {
		return 0
	}
	c, k := s.clockAt(j)
	if k == j {
		return 0
	}
	if s.w(j) == "час" && c.mer == merNone {
		return 0
	}
	if c.bare() {
		if has(hourWords, s.w(k-1)) && (c.h >= 13 || c.h >= 7 && s.dated(j-1)) && c.h <= 23 && k-1 > j {
			return s.add(fact{mark: markTime, clock: c}, i, k-i) // «завтра 15 ч созвон», «5 января 10 часов к врачу»
		}
		// «созвон завтра 15» — число сразу после даты и на краю фразы
		if s.isNum(j) && s.taken(j-1) && s.edge(k) && !s.decimal(j) && c.h >= 7 && c.h <= 23 {
			return s.add(fact{mark: markTime, clock: c}, i, k-i)
		}
		return 0
	}
	// «3 дня» без предлога — это длительность или срок, а не 15:00.
	if (c.mer == merDay || c.mer == merNight) && !c.minutes && s.isNum(j) && !s.taken(j-1) {
		return 0
	}
	return s.add(fact{mark: markTime, clock: c}, i, k-i)
}

// ─── Часть дня ─────────────────────────────────────────────────────────────

func (s *scanner) matchPart(i int) int {
	w := s.w(i)
	if w == "" {
		return 0
	}
	put := func(p Part, n int) int { return s.add(fact{mark: markPart, part: p}, i, n) }
	switch fixTypo(w) {
	case "утром", "утречком", "поутру":
		return put(PartMorning, 1)
	case "вечером", "вечерком":
		return put(PartEvening, 1)
	}
	switch w {
	case "рано", "ранним":
		if fixTypo(s.w(i+1)) == "утром" {
			return put(PartMorning, 2)
		}
	case "поздно", "поздним":
		if n := fixTypo(s.w(i + 1)); n == "вечером" || n == "ночью" {
			return put(PartLate, 2)
		}
	case "днем":
		if s.w(i-1) == "с" || s.w(i+1) == "рождения" {
			return 0 // «поздравить с днём рождения»
		}
		return put(PartDay, 1)
	case "ночью":
		return put(PartNight, 1)
	case "с":
		if s.w(i+1) == "утра" || s.w(i+1) == "утречка" {
			return put(PartMorning, 2)
		}
	case "до", "после", "в", "перед", "к", "ближе", "под":
		k := i + 1
		if w == "ближе" && s.w(k) == "к" {
			k++
		} else if w == "ближе" {
			return 0
		}
		n := k + 1 - i
		switch s.w(k) {
		case "обеда":
			if w == "до" {
				return put(PartMorning, n)
			}
			if w == "после" {
				return put(PartAfternoon, n)
			}
		case "обед", "обеденный":
			if w == "в" {
				if s.w(k+1) == "перерыв" {
					n++
				}
				return put(PartLunch, n)
			}
		case "обеду":
			return put(PartLunch, n)
		case "работы", "учебы", "школы", "универа", "института":
			if w == "после" {
				return put(PartEvening, n)
			}
		case "вечеру", "вечер":
			if w != "в" {
				return put(PartEvening, n)
			}
		case "сном":
			if w == "перед" {
				return put(PartLate, n)
			}
		case "утру":
			return put(PartMorning, n)
		case "первой", "второй":
			if w == "в" && s.w(k+1) == "половине" && s.w(k+2) == "дня" {
				p := PartMorning
				if s.w(k) == "второй" {
					p = PartAfternoon
				}
				return put(p, k+3-i)
			}
		}
	case "во":
		if s.w(i+1) == "второй" && s.w(i+2) == "половине" && s.w(i+3) == "дня" {
			return put(PartAfternoon, 4)
		}
	}
	return 0
}

// ─── Длительность ──────────────────────────────────────────────────────────

func (s *scanner) matchAllDay(i int) int {
	j := i
	if s.w(j) == "на" {
		j++
	}
	if w := s.w(j); (w == "весь" || w == "целый") && s.w(j+1) == "день" {
		return s.add(fact{mark: markDuration, allDay: true}, i, j+2-i)
	}
	return 0
}

func (s *scanner) matchDuration(i int) int {
	j := s.skipApprox(i)
	for s.w(j) == "минимум" || s.w(j) == "максимум" {
		j++
	}
	na := s.w(j) == "на"
	if na {
		j++
		for has(approxWords, s.w(j)) {
			j++
		}
	}
	minutes, k := s.durationAt(j, na)
	if k == j || minutes <= 0 || minutes > 16*60 {
		return 0
	}
	// Одинокое «минут 5» или «час» внутри другого предлога сюда не попадает: предлог съел бы matchClock.
	if !na && j == i && i > 0 {
		switch s.w(i - 1) {
		case "в", "к", "до", "с", "через", "после", "за", "каждые", "каждый", "по", "около":
			if !s.taken(i - 1) {
				return 0
			}
		}
	}
	return s.add(fact{mark: markDuration, minute: minutes}, i, k-i)
}

// durationAt разбирает длительность с позиции j. na — перед ней стояло «на» (тогда «час» — точно длительность).
func (s *scanner) durationAt(j int, na bool) (minutes, next int) {
	w := s.w(j)
	switch w {
	case "полчаса", "получаса", "полчасика", "получасовой", "получасовая", "получасовую":
		return 30, j + 1
	case "пол":
		k := j + 1
		if s.punct(k, "-") {
			k++
		}
		if has(hourWords, s.w(k)) {
			return 30, k + 1
		}
		return 0, j
	case "полтора", "полутора":
		if has(hourWords, s.w(j+1)) {
			return 90, j + 2
		}
		return 0, j
	case "полуторачасовой", "полуторачасовая", "полуторачасовую":
		return 90, j + 1
	case "двухчасовой", "двухчасовая", "двухчасовую":
		return 120, j + 1
	case "трехчасовой", "трехчасовая", "трехчасовую":
		return 180, j + 1
	case "час", "часик", "часок":
		if s.w(j+1) == "пик" || (s.w(j+1) == "в" && !na) || s.w(j-1) == "тихий" || s.w(j-1) == "комендантский" {
			return 0, j
		}
		if _, isTime := meridiems[s.w(j+1)]; isTime {
			return 0, j // «на час дня» — время
		}
		// «час-полтора»
		if s.punct(j+1, "-") && s.w(j+2) == "полтора" {
			end := j + 3
			if has(hourWords, s.w(end)) {
				end++
			}
			return 90, end
		}
		if m, k, ok := s.minutesTail(j + 1); ok {
			return 60 + m, k
		}
		if na || w != "час" || s.edge(j+1) || s.taken(j-1) || s.edge(j-1) || s.w(j+1) == "на" {
			return 60, j + 1
		}
		return 0, j
	case "часа", "часов", "минут", "минуток", "минуты":
		// «часа два», «минут на 20», «минут 40»
		k := j + 1
		if s.w(k) == "на" {
			k++
		}
		if n, nx, ok := s.number(k); ok && n > 0 {
			if has(hourWords, w) {
				if n > 12 || has(minuteWords, s.w(nx)) {
					return 0, j
				}
				return n * 60, nx
			}
			return n, nx
		}
		return 0, j
	}

	n, k, ok := s.number(j)
	if !ok || n > 960 {
		return 0, j
	}
	// «15-минутный», «2-часовая»
	if s.isNum(j) && s.punct(k, "-") && s.tight(k) && s.tight(k+1) {
		if hasStem(s.w(k+1), []string{"минутн"}) {
			return n, k + 2
		}
		if hasStem(s.w(k+1), []string{"часов"}) {
			return n * 60, k + 2
		}
	}
	// «1,5 часа», «2.5 ч»
	if s.isNum(j) && (s.punct(k, ",") || s.punct(k, ".")) && s.tight(k) && s.isNum(k+1) && s.tight(k+1) &&
		len(s.t[k+1].raw) == 1 && has(hourWords, s.w(k+2)) {
		return n*60 + s.t[k+1].num*6, s.dot(k + 3)
	}
	// «2 с половиной часа»
	if s.w(k) == "с" && s.w(k+1) == "половиной" && has(hourWords, s.w(k+2)) {
		return n*60 + 30, k + 3
	}
	if has(hourWords, s.w(k)) {
		k = s.dot(k + 1)
		if _, isTime := meridiems[s.w(k)]; isTime || n > 12 || n >= 7 && !na && s.dated(j-1) && !has(hoursOf, s.w(k)) {
			return 0, j // «на 3 часа дня», «15 часов» — время
		}
		if s.w(k) == "в" && s.w(k-1) == "часов" {
			return 0, j
		}
		if m, nx, ok := s.minutesTail(k); ok {
			return n*60 + m, nx
		}
		return n * 60, k
	}
	if has(minuteWords, s.w(k)) {
		if _, _, isTime := s.ordinal(k + 1); isTime {
			return 0, j // «десять минут шестого»
		}
		return n, s.dot(k + 1)
	}
	// «30м» вплотную и на краю фразы
	if s.w(k) == "м" && s.tight(k) && na && (s.edge(k+1) || s.taken(k+1)) {
		return n, k + 1
	}
	return 0, j
}

// minutesTail — хвост «[и] 20 минут» / «20м» после часов.
func (s *scanner) minutesTail(k int) (m, next int, ok bool) {
	if s.w(k) == "и" {
		k++
	}
	v, nx, isNumber := s.number(k)
	if !isNumber || v >= 60 {
		return 0, k, false
	}
	if has(minuteWords, s.w(nx)) || (s.w(nx) == "м" && s.tight(nx)) {
		return v, s.dot(nx + 1), true
	}
	return 0, k, false
}

// ─── Срочность ─────────────────────────────────────────────────────────────

func (s *scanner) matchPriority(i int) int {
	switch s.w(i) {
	case "срочно", "срочное", "asap", "горит":
		n := 1
		for s.punct(i+n, "!") || s.punct(i+n, ":") {
			n++
		}
		return s.add(fact{mark: markPriority}, i, n)
	case "важно":
		// Метка «важно: …» и «важно проверка» уходит; «это важно учесть» остаётся как есть, но тоже срочное.
		if s.punct(i+1, ":") || s.punct(i+1, "!") || s.edge(i+1) || s.edge(i-1) && s.w(i+1) != "" {
			n := 1
			for s.punct(i+n, "!") || s.punct(i+n, ":") {
				n++
			}
			return s.add(fact{mark: markPriority}, i, n)
		}
		if isInfinitive(s.w(i+1)) && s.taken(i-1) { // «завтра важно забрать справку»
			return s.add(fact{mark: markPriority}, i, 1)
		}
		s.facts = append(s.facts, fact{mark: markPriority, from: i, to: i})
		return 0
	case "важная", "важный", "важное", "важную", "важные":
		s.facts = append(s.facts, fact{mark: markPriority, from: i, to: i})
		return 0
	}
	if s.punct(i, "!") && s.punct(i+1, "!") {
		n := 2
		for s.punct(i+n, "!") {
			n++
		}
		return s.add(fact{mark: markPriority}, i, n)
	}
	return 0
}

// upperFirst делает первую букву заглавной, не трогая остальные («iPhone», «СМС» сохраняются).
func upperFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return s
	}
	return string(unicode.ToUpper(r)) + s[size:]
}
