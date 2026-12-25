package quickadd

import (
	"fmt"
	"strings"
	"testing"
)

func rulesText(r Rules) string {
	hm := func(m int) string {
		if m == NoTime {
			return "-"
		}
		return fmt.Sprintf("%02d:%02d", m/60, m%60)
	}
	var out []string
	for _, l := range r.Limits {
		out = append(out, fmt.Sprintf("граница %v %s..%s", l.Days, hm(l.NotBefore), hm(l.NotAfter)))
	}
	for _, b := range r.Busy {
		out = append(out, fmt.Sprintf("занят %v %s-%s", b.Days, hm(b.From), hm(b.To)))
	}
	return strings.Join(out, "; ")
}

func TestParseRules(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Не ставь созвоны раньше 11:00, по пятницам — без встреч после 16:00.",
			"граница [] 11:00..-; граница [Friday] -..16:00"},
		{"репетитор по вторникам в 18:00", "занят [Tuesday] 18:00-19:00"},
		{"по вт и чт английский с 19 до 20:30", "занят [Tuesday Thursday] 19:00-20:30"},
		{"ничего не ставь позже 21", "граница [] -..21:00"},
		{"после 9 ничего не ставь", "граница [] -..21:00"},
		{"до 11 не беспокоить", "граница [] 11:00..-"},
		// режим питания расписания не касается
		{"не ем после 18, кофе после 4 не пью", ""},
		{"обед с 13 до 14", "занят [] 13:00-14:00"},
		{"каждый день в 8 прогулка с собакой", "занят [] 08:00-09:00"},
		{"удалёнка, люблю тишину", ""},
		{"", ""},
	}
	for _, c := range cases {
		t.Run(c.in, func(t *testing.T) {
			if got := rulesText(ParseRules(c.in)); got != c.want {
				t.Errorf("\n  получено  %s\n  ожидалось %s", got, c.want)
			}
		})
	}
}

func TestGuess(t *testing.T) {
	cases := []struct {
		title   string
		minutes int
		effort  Effort
	}{
		{"Позвонить маме", 15, EffortLight},
		{"Отправить отчёт", 15, EffortLight},
		{"Отчёт по продажам", 90, EffortDeep},
		{"Созвон с Аней", 30, EffortNormal},
		{"Встреча с заказчиком", 60, EffortNormal},
		{"Купить молоко", 30, EffortLight},
		{"Заменить лампочку", 30, EffortNormal},
		{"Субботник", 60, EffortNormal},
	}
	for _, c := range cases {
		if got := Guess(c.title); got.Minutes != c.minutes || got.Effort != c.effort {
			t.Errorf("%q: %+v, ожидалось %d мин, усилие %d", c.title, got, c.minutes, c.effort)
		}
	}
}

func TestDateHints(t *testing.T) {
	got := strings.Join(DateHints("в среду отчёт, а в следующий вторник созвон", testNow), "; ")
	want := "«в среду» = 2026-12-30 (среда); «в следующий вторник» = 2026-12-29 (вторник)"
	if got != want {
		t.Errorf("\n  получено  %s\n  ожидалось %s", got, want)
	}
	if c := Calendar(testNow, 2); c != "2026-12-25 пятница (сегодня); 2026-12-26 суббота (завтра)" {
		t.Errorf("календарь: %s", c)
	}
}
