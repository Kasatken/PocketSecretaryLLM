package quickadd

import "strings"

// trailing — слова, которые остаются «висеть» после того, как время вынули из фразы.
var trailing = set("в", "во", "на", "с", "со", "к", "ко", "до", "от", "и", "а", "но", "по", "около", "примерно", "часов", "потом", "затем", "напомни", "напомните")

// title собирает название из свободных токенов: без времени, вводных слов и лишних знаков.
func (s *scanner) title(from, to int) string {
	k := from
	nominative := false
lead:
	for k < to {
		t := s.t[k]
		switch {
		case t.mark != markNone, t.kind == kindPunct && !strings.Contains("«\"“„(#@", t.norm):
			k++
		case t.norm == "не" && (s.w(k+1) == "забыть" || s.w(k+1) == "забудь") && k+2 < to:
			k += 2
		case has(createVerbs, t.norm) && s.titleWords(k+1, to) > 0:
			nominative = true
			k++
		case (t.norm == "про" || t.norm == "о" || t.norm == "об") && k > from:
			nominative = true
			k++
		case has(leadFillers, t.norm) && s.titleWords(k+1, to) > 0:
			nominative = nominative || t.norm == "задачу"
			k++
		default:
			break lead
		}
	}

	var b strings.Builder
	last := ""   // последнее записанное слово или знак
	cut := false // между прошлым и текущим токеном что-то вынули
	first := true
	for ; k < to; k++ {
		t := s.t[k]
		if t.mark != markNone {
			cut = true
			continue
		}
		if t.kind == kindWord && t.norm == "в" && s.w(k+1) == "календарь" {
			k++
			cut = true
			continue
		}
		raw := t.raw
		if first && nominative {
			if nom, ok := accusative[t.norm]; ok {
				raw = nom
			}
		}
		if t.kind == kindPunct && strings.Contains(",.;:!", t.norm) {
			if last == "" || strings.Contains(",.;:!", last) {
				cut = true
				continue
			}
			b.WriteString(raw)
			last, cut = t.norm, false
			continue
		}
		if b.Len() > 0 && (t.gap || cut) {
			b.WriteByte(' ')
		}
		b.WriteString(raw)
		last, cut, first = t.norm, false, false
	}

	out := strings.NewReplacer("()", "", "( )", "", "«»", "", "\"\"", "").Replace(b.String())
	out = trimTitle(out)
	return upperFirst(out)
}

func trimTitle(s string) string {
	for {
		before := s
		s = strings.Trim(s, " ,.;:-–—+&/|!")
		if i := strings.LastIndexByte(s, ' '); i > 0 && has(trailing, normalizeWord(s[i+1:])) {
			s = s[:i]
		}
		if s == before {
			return s
		}
	}
}

// leftover — в названии осталось что-то похожее на время, которое мы не поняли.
// Лучше отдать такую фразу ИИ, чем молча поставить дело не туда.
func (s *scanner) leftover(g group) bool {
	for k := g.from; k < g.to; k++ {
		t := s.t[k]
		if t.mark != markNone {
			continue
		}
		if t.kind == kindWord {
			if _, ok := weekdays[t.norm]; ok && s.w(k+1) != "разработки" {
				return true
			}
			switch {
			case has(monthMentions, t.norm), has(hourWords, t.norm) && t.norm != "ч", t.norm == "через" && (s.isNum(k+1) || cardinals[s.w(k+1)] > 0),
				t.norm == "вчера", t.norm == "позавчера", t.norm == "утра", t.norm == "вечера" && s.w(k-1) != "итоги":
				return true
			}
			if has(numeralDay, t.norm) && s.isNum(k-1) || neuterOrdinals[t.norm] > 12 {
				return true // «30 число», «тридцатое» — если дошло сюда, день не поняли
			}
			if m := meridiems[t.norm]; m == merNight {
				return true
			}
			if _, ok := ordinals[t.norm]; ok { // «в половину третьего», «двадцать девятого» — если дошло сюда, не поняли
				return true
			}
			if t.norm == "через" && has(dayWords, s.w(k+1)) { // «через день»
				return true
			}
			continue
		}
		if t.kind == kindNum && s.strayNumber(k, k == g.from) {
			return true
		}
	}
	return false
}

func (s *scanner) hasDate() bool {
	for i := range s.facts {
		if s.facts[i].mark == markDate {
			return true
		}
	}
	return false
}

// clockFrom — на позиции k начинается распознанное время.
func (s *scanner) clockFrom(k int) bool {
	return k < len(s.t) && s.t[k].mark == markTime
}

// strayNumber — число, которое может оказаться часом или числом месяца, но прочитать его так мы не смогли.
// lead — оно стоит первым в деле.
func (s *scanner) strayNumber(k int, lead bool) bool {
	t := s.t[k]
	if m := monthOf(s.w(k + 1)); m != 0 && len(t.raw) <= 2 {
		if _, ok := s.monthDay(t.num, m, 0); !ok { // «31 ноября», «32 декабря»: такого дня нет
			return true
		}
	}
	if t.num < 0 || t.num > 31 || len(t.raw) > 2 || s.decimal(k-2) {
		return false
	}
	prev := s.w(k - 1)
	// «ужин 30 в 19 часов»: число месяца или номер автобуса? Дня в деле больше нет — лучше спросить.
	if t.num >= 1 && !s.hasDate() && (s.clockFrom(k+1) || s.isNum(k+1) && s.t[k+1].num >= 1 && s.t[k+1].num <= 12 && s.clockFrom(k+2)) {
		return true
	}
	switch {
	case s.punct(k+1, ":") && s.isNum(k+2):
		return true
	case s.ordinalSuffix(k+1) > k+1, prev == "на" && has(dayWords, s.w(k+1)): // «у 5-го», «на 3 дня»
		return true
	case s.punct(k+1, "-") && s.dated(k+2): // «отпуск 5-10 января»
		return true
	case s.decimal(k): // «9.1» — девятое января или версия?
		m := s.t[k+2]
		return s.punct(k+1, ".") && len(m.raw) == 1 && m.num >= 1 && !s.counted(k+3) && !hasStem(prev, versionStems)
	case s.counted(k + 1):
		return false
	case lead && s.taken(k+1): // «28 в 15 стоматолог»
		return true
	case prev == "на" && (s.edge(k+1) || s.taken(k+1) || has(prepositions, s.w(k+1)) || isInfinitive(s.w(k+1))): // «такси на 6»
		return true
	}
	switch prev {
	case "в", "во", "к", "до", "с", "после": // «в 11» перед словом, похожим на счётное, но не из словаря
		if prev == "в" && t.num == 1 && s.isNum(k-2) {
			return false // «шампунь 2 в 1»
		}
		return !s.tight(k+1) || s.punct(k+1, "-")
	}
	return false
}
