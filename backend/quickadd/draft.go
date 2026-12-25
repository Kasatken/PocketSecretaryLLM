package quickadd

import "time"

// Draft — разобранное дело в том виде, в каком его видит клиент. Сервер отдаёт его в ответ на фразу,
// клиент может поправить любое поле и вернуть обратно.
type Draft struct {
	Title    string `json:"title"`
	Date     string `json:"date,omitempty"`      // YYYY-MM-DD; пусто — любой ближайший день
	Until    string `json:"until,omitempty"`     // «до пятницы»
	Flexible bool   `json:"flexible,omitempty"`  // «на следующей неделе»: день можно двигать вперёд
	DayGuess bool   `json:"day_guess,omitempty"` // день не назван, date — догадка: выбранный в календаре день важнее
	Time     string `json:"time,omitempty"`      // HH:MM; пусто — подобрать
	After    string `json:"after,omitempty"`     // «после 18:00»
	Deadline string `json:"deadline,omitempty"`  // «до 18:00»
	Duration int    `json:"duration,omitempty"`  // минуты
	Guess    int    `json:"guess,omitempty"`     // прикидка длительности, если её не назвали
	Part     string `json:"part,omitempty"`
	AllDay   bool   `json:"all_day,omitempty"`
	High     bool   `json:"high,omitempty"`
	Follows  bool   `json:"follows,omitempty"`
	ColorID  string `json:"color_id,omitempty"`
}

// Mark — подсвеченный кусок фразы. Границы в единицах UTF-16.
type Mark struct {
	From int    `json:"from"`
	To   int    `json:"to"`
	Kind string `json:"kind"`
}

// Answer — ответ на фразу: один и тот же у сервера и у демо-версии сайта (cmd/demo-parser).
type Answer struct {
	Ready  bool    `json:"ready"`
	Reason Reason  `json:"reason"`
	Tasks  []Draft `json:"tasks"`
	Spans  []Mark  `json:"spans"`
	Ask    *AskDTO `json:"ask,omitempty"`
}

// AskDTO — число, про которое надо спросить: где оно в тексте и какой это был бы день.
type AskDTO struct {
	From int    `json:"from"`
	To   int    `json:"to"`
	Date string `json:"date"`
}

// Answer готовит результат к отправке клиенту.
func (r Result) Answer() Answer {
	a := Answer{Ready: r.Ready, Reason: r.Reason, Tasks: make([]Draft, 0, len(r.Tasks)), Spans: make([]Mark, 0, len(r.Spans))}
	for _, t := range r.Tasks {
		a.Tasks = append(a.Tasks, draftOf(t))
	}
	for _, s := range r.Spans {
		a.Spans = append(a.Spans, Mark(s))
	}
	if r.Ask != nil {
		a.Ask = &AskDTO{From: r.Ask.From, To: r.Ask.To, Date: dateText(r.Ask.Date)}
	}
	return a
}

func draftOf(t Task) Draft {
	d := Draft{
		Title: t.Title, Date: dateText(t.Date), Until: dateText(t.Due), Flexible: t.SoftDate,
		DayGuess: t.DayGuess && !t.Date.IsZero(),
		Time:     minuteText(t.Start), After: minuteText(t.After), Deadline: minuteText(t.Deadline),
		Duration: t.Duration, Part: string(t.Part), AllDay: t.AllDay, High: t.High, Follows: t.Follows,
	}
	if t.Duration == 0 && !t.AllDay {
		d.Guess = Guess(t.Title).Minutes
	}
	return d
}

func dateText(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(time.DateOnly)
}

func minuteText(m int) string {
	if m == NoTime {
		return ""
	}
	return time.Date(2000, 1, 1, 0, m, 0, 0, time.UTC).Format("15:04")
}
