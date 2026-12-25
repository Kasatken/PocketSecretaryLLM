package quickadd

import (
	"fmt"
	"strings"
	"testing"
)

// Один и тот же вечер 30 декабря, названный по-разному. testNow — пятница, 25 декабря 2026, поэтому это ещё и среда.
var (
	comboDays = []string{
		"30 декабря", "30-го декабря", "30го декабря", "30 дек", "30 дек.", "30.12", "30/12", "30.12.26", "30.12.2026", "2026-12-30",
		"30 декабря 2026", "30 декабря 2026 года", "тридцатого декабря", "тридцатое декабря",
		"30 число", "30 числа", "30-го числа", "30-е число", "30-ое число", "30го", "30-го", "тридцатого числа", "тридцатое число",
		"на 30 декабря", "на 30 число", "на 30-е", "на 30-е число", "на тридцатое",
		"в среду", "среда", "ср", "на среду", "в эту среду", "в среду 30 декабря", "в среду, 30 декабря", "среда 30 декабря", "30 декабря, среда", "30 декабря в среду",
		"в среду 30-го", "в среду 30 числа", "через 5 дней", "через пять дней",
	}
	comboTimes = []string{
		"в 19", "в 19 часов", "в 19ч", "в 19:00", "в 19.00", "в 19-00", "в 19 00", "19:00", "19 часов", "на 19:00", "на 19 часов",
		"в 7 вечера", "в семь вечера", "7 вечера", "в 7 часов вечера", "в девятнадцать", "ровно в 19:00",
	}
	comboTitles = []string{"ужин с Леной", "позвонить маме", "стоматолог", "забрать торт", "День рождения Оли"}
)

// combos перебирает фразы и считает, сколько поняты неверно (молча) и сколько вызвали вопрос.
func combos(t *testing.T, days, times []string, want func(title string) string, line func(Task) string) (total, wrong, asked int) {
	t.Helper()
	for _, day := range days {
		for _, clock := range times {
			for i, title := range comboTitles {
				for _, p := range [][3]string{{title, day, clock}, {title, clock, day}, {day, clock, title}, {day, title, clock}, {clock, day, title}, {clock, title, day}} {
					text := strings.Join(p[:], []string{" ", ", "}[i%2])
					total++
					res := Parse(text, testNow)
					if !res.Ready {
						asked++
						if asked <= 12 {
							t.Logf("переспросили: %s", text)
						}
						continue
					}
					var got []string
					for _, x := range res.Tasks {
						got = append(got, line(x))
					}
					if all := strings.Join(got, "; "); all != want(title) {
						wrong++
						if wrong <= 25 {
							t.Errorf("%-50s → %s", text, all)
						}
					}
				}
			}
		}
	}
	t.Logf("фраз %d, молча неверно %d, переспросили %d", total, wrong, asked)
	return total, wrong, asked
}

func sameTitle(s string) string { return upperFirst(normalizeWord(s)) }

// Ошибиться молча нельзя ни разу; переспросить можно, но редко — не чаще одной фразы из ста.
func TestDayAndTimeInAnyOrder(t *testing.T) {
	total, _, asked := combos(t, comboDays, comboTimes,
		func(title string) string { return sameTitle(title) + " 2026-12-30 1140" },
		func(x Task) string {
			return fmt.Sprintf("%s %s %d", sameTitle(x.Title), x.Date.Format("2006-01-02"), x.Start)
		})
	if asked*100 > total {
		t.Errorf("переспросили %d раз из %d", asked, total)
	}
}

func TestDayAndSpanInAnyOrder(t *testing.T) {
	spans := []string{"с 19 до 21", "с 19:00 до 21:00", "19:00-21:00", "19:00–21:00", "с 7 до 9 вечера", "в 19 на 2 часа", "в 19:00 на два часа", "19:00 на 2 ч", "в 19 часов на 2 часа"}
	total, _, asked := combos(t, comboDays, spans,
		func(title string) string { return sameTitle(title) + " 2026-12-30 1140+120" },
		func(x Task) string {
			return fmt.Sprintf("%s %s %d+%d", sameTitle(x.Title), x.Date.Format("2006-01-02"), x.Start, x.Duration)
		})
	if asked*100 > total*3 {
		t.Errorf("переспросили %d раз из %d", asked, total)
	}
}

// Число до двенадцати легко спутать с часом: «5 января», «5 число».
func TestSmallDayInAnyOrder(t *testing.T) {
	days := []string{"5 января", "5-го января", "5 янв", "05.01", "5 января 2027", "5.01.2027", "2027-01-05", "пятого января", "пятое января", "5 числа", "5 число", "5-го числа", "на 5 января", "на 5 число", "через 11 дней"}
	total, _, asked := combos(t, days, comboTimes,
		func(title string) string { return sameTitle(title) + " 2027-01-05 1140" },
		func(x Task) string {
			return fmt.Sprintf("%s %s %d", sameTitle(x.Title), x.Date.Format("2006-01-02"), x.Start)
		})
	if asked*100 > total*2 {
		t.Errorf("переспросили %d раз из %d", asked, total)
	}
}
