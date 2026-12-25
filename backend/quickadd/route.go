package quickadd

import "strings"

const (
	maxLineRunes  = 170 // длиннее — уже рассказ, а не дело
	maxTitleRunes = 90
)

// route решает, не нужна ли фразе языковая модель. ReasonNone — справимся сами.
func (s *scanner) route(groups []group) Reason {
	lineStart := 0
	for k, t := range s.t {
		if t.kind == kindBreak {
			lineStart = t.to
			continue
		}
		if t.to-lineStart > maxLineRunes {
			return ReasonLong
		}
		if t.kind == kindPunct && t.norm == "?" {
			return ReasonQuestion
		}
		if t.kind != kindWord || t.mark != markNone {
			continue
		}
		if r := s.routeWord(k, t.norm); r != ReasonNone {
			return r
		}
	}
	for _, g := range groups {
		if len([]rune(s.title(g.from, g.to))) > maxTitleRunes {
			return ReasonLong
		}
	}
	return ReasonNone
}

func (s *scanner) routeWord(k int, w string) Reason {
	switch {
	case has(editWords, w), has(moveVerbs, w) && s.hasClock(group{to: len(s.t)}):
		return ReasonEdit
	case has(askWords, w) && s.edge(k-1) && !s.punct(k+1, "-"):
		return ReasonQuestion
	case has(planningWords, w), has(conditionWords, w):
		return ReasonPlanning
	case strings.HasPrefix(w, "кажд"), strings.HasPrefix(w, "ежедневн"), strings.HasPrefix(w, "еженедельн"),
		strings.HasPrefix(w, "ежемесячн"), strings.HasPrefix(w, "регулярн"), has(recurringDays, w):
		return ReasonRecurring
	}
	switch w {
	case "сколько":
		if s.w(k-1) == "во" {
			return ReasonQuestion
		}
	case "как":
		if s.w(k+1) == "нибудь" || s.punct(k+1, "-") && s.w(k+2) == "нибудь" {
			return ReasonUnclear
		}
		if s.edge(k - 1) { // «как починят лифт», «как лучше доехать»
			return ReasonRelative
		}
	case "что": // «что у меня завтра»; а «что купить: …» — это список
		if n := s.w(k + 1); s.edge(k-1) && (s.taken(k+1) || n == "у" || n == "там" || n == "по" || n == "на" || n == "запланировано" || n == "будет") {
			return ReasonQuestion
		}
	case "раз", "раза":
		// «3 раза в неделю», «раз в две недели»
		if s.w(k+1) == "в" {
			unit := k + 2
			if _, next, ok := s.number(unit); ok {
				unit = next
			}
			if u := s.w(unit); has(dayWords, u) || has(weekWords, u) || has(monthWords, u) || has(hourWords, u) {
				return ReasonRecurring
			}
		}
		if s.w(k-1) == "несколько" || s.w(k-1) == "пару" {
			return ReasonPlanning
		}
	case "найди", "выдели", "освободи", "найти", "выделить", "освободить":
		if n := s.w(k + 1); n == "время" || n == "окно" || n == "час" || n == "слот" || n == "место" || n == "мне" {
			return ReasonPlanning
		}
	case "время":
		if s.w(k-1) == "когда" || s.w(k+1) == "на" {
			return ReasonPlanning
		}
	case "когда":
		return ReasonPlanning
	case "или":
		if s.taken(k-1) || s.taken(k+1) { // «в среду или четверг»
			return ReasonPlanning
		}
	case "но":
		if s.w(k+1) == "не" || s.w(k+1) == "только" || s.taken(k+1) {
			return ReasonPlanning
		}
	case "не":
		if s.taken(k+1) || s.w(k+1) == "раньше" || (s.w(k+1) == "позже" || s.w(k+1) == "позднее") && s.taken(k+2) || s.w(k+1) == "в" && s.taken(k+2) {
			return ReasonPlanning
		}
	case "знаю":
		if s.w(k-1) == "не" {
			return ReasonPlanning
		}
	case "между":
		return ReasonRelative
	case "перед", "после":
		if s.w(k+1) != "" || s.taken(k+1) || s.isNum(k+1) {
			return ReasonRelative
		}
	case "до":
		if hasStem(s.w(k+1), eventAnchors) {
			return ReasonRelative
		}
	case "за":
		// «за час до встречи», «за 3 дня выучить»
		if s.taken(k+1) || s.isNum(k+1) && has(dayWords, s.w(k+2)) || cardinals[s.w(k+1)] > 0 && has(dayWords, s.w(k+2)) {
			return ReasonRelative
		}
		if has(hourWords, s.w(k+1)) || has(dayWords, s.w(k+1)) || has(weekWords, s.w(k+1)) {
			return ReasonRelative
		}
	case "полгода", "весной", "летом", "осенью", "зимой", "месяце", "конце", "начале", "середине":
		return ReasonUnclear
	case "через":
		if n := s.w(k + 1); n == "полгода" || n == "год" || n == "несколько" || n == "квартал" {
			return ReasonUnclear
		}
	case "дважды", "трижды", "понедельники", "вторники", "четверги":
		return ReasonRecurring
	case "течение", "протяжении":
		return ReasonPlanning
	}
	return ReasonNone
}

// eventAnchors — «до созвона», «до отъезда»: точка отсчёта — другое событие.
var eventAnchors = []string{"созвон", "встреч", "совещан", "урок", "стоматолог", "врач", "тренировк", "отъезд",
	"вылет", "поезд", "дедлайн", "экзамен", "защит", "начал", "праздник", "отпуск", "планерк", "ужин", "завтрак", "сна"}
