package quickadd

import "strings"

// Effort — сколько сил требует дело. От этого зависит, в какое окно дня его ставить.
type Effort uint8

// Уровни усилий.
const (
	EffortNormal Effort = iota
	EffortDeep          // код, отчёт, учёба — в часы пиковой концентрации
	EffortLight         // купить, позвонить, почитать — в любое время, лучше ближе к вечеру
)

// Estimate — оценка дела по названию.
type Estimate struct {
	Minutes int
	Effort  Effort
	Home    bool // быт и поручения
}

type estimateRule struct {
	stems []string
	est   Estimate
}

// estimateRules проверяются по порядку: сначала глаголы-поручения («отправить отчёт» — это 15 минут,
// а не работа над отчётом), потом события, потом большая работа.
var estimateRules = []estimateRule{
	{[]string{"позвон", "набрать", "ответить", "отправ", "скинуть", "переслать", "распечат", "оплат", "заплат", "записат",
		"заброниров", "продлить", "поздрав", "выключ", "включ", "полить", "покормить", "вынести", "передать", "отписат"},
		Estimate{Minutes: 15, Effort: EffortLight}},
	{[]string{"купить", "забрать", "отнести", "отдать", "отвезти", "заехать", "зайти", "заскочить", "заказать", "аптек",
		"магазин", "продукт", "покупк", "посылк", "почт"},
		Estimate{Minutes: 30, Effort: EffortLight, Home: true}},
	{[]string{"завтрак", "кофе"}, Estimate{Minutes: 30, Effort: EffortLight}},
	{[]string{"обед"}, Estimate{Minutes: 60, Effort: EffortLight}},
	{[]string{"ужин"}, Estimate{Minutes: 90, Effort: EffortLight}},
	{[]string{"зарядк", "пробежк", "побегать", "растяжк", "медитац"}, Estimate{Minutes: 30}},
	{[]string{"трениров", "спортзал", "фитнес", "йог", "бассейн", "футбол", "теннис", "качалк", "прогулк", "погулять"}, Estimate{Minutes: 60}},
	{[]string{"созвон", "звонок", "дейлик", "планерк", "летучк", "синк", "стендап", "колл"}, Estimate{Minutes: 30}},
	{[]string{"кино", "фильм", "театр", "концерт", "спектакл"}, Estimate{Minutes: 150, Effort: EffortLight}},
	{[]string{"почитать", "чтение", "сериал"}, Estimate{Minutes: 30, Effort: EffortLight}},
	{[]string{"уборк", "убрат", "стирк", "постира", "готовк", "приготов", "погладить", "помыть", "разобрать балкон", "полить"},
		Estimate{Minutes: 60, Effort: EffortLight, Home: true}},
	{[]string{"отчет", "стать", "диплом", "курсов", "презентац", "реферат", "доклад", "верстк", "сверстать", "макет", "прототип",
		"программ", "рефактор", "код", "подготов", "выучить", "учить", "экзамен", "смет", "сценари"},
		Estimate{Minutes: 90, Effort: EffortDeep}},
	{[]string{"встреч", "совещан", "собеседован", "интервью", "консультац", "демо", "ретро", "урок", "занят", "лекц", "репетитор",
		"стоматолог", "врач", "терапевт", "анализ", "массаж", "стрижк", "маникюр", "парикмахер", "барбер"},
		Estimate{Minutes: 60}},
}

// Guess прикидывает длительность и тяжесть дела по названию. Незнакомое поручение — полчаса, событие — час.
func Guess(title string) Estimate {
	words := strings.FieldsFunc(normalizeWord(title), func(r rune) bool { return r == ' ' || r == ',' || r == '-' })
	for _, rule := range estimateRules {
		for _, w := range words {
			if hasStem(w, rule.stems) {
				return rule.est
			}
		}
	}
	if len(words) > 0 && isInfinitive(words[0]) {
		return Estimate{Minutes: 30}
	}
	return Estimate{Minutes: 60}
}
