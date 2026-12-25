package quickadd

import "testing"

// Клиент подставляет выбранный в календаре день только туда, где человек его не назвал.
func TestDayGuess(t *testing.T) {
	for text, want := range map[string][]bool{
		"ужин в 19":                           {true},
		"ужин вечером":                        {true},
		"ужин 30 декабря в 19":                {false},
		"ужин сегодня в 19":                   {false},
		"ужин в среду вечером":                {false},
		"созвон через 2 часа":                 {false},
		"в 14 созвон, в 19 ужин":              {true, true},
		"завтра в 14 созвон, в 19 ужин":       {false, false},
		"завтра:\n- в 14 созвон\n- в 19 ужин": {false, false},
		"купить молоко":                       {false}, // дня нет совсем — догадки тоже
	} {
		a := Parse(text, testNow).Answer()
		if len(a.Tasks) != len(want) {
			t.Errorf("%q: дел %d, ожидалось %d", text, len(a.Tasks), len(want))
			continue
		}
		for i, d := range a.Tasks {
			if d.DayGuess != want[i] {
				t.Errorf("%q: дело %d, день %s — догадка: %v", text, i+1, d.Date, d.DayGuess)
			}
		}
	}
}
