//go:build js && wasm

// Команда demo-parser — тот же разбор фраз, что и на сервере, собранный для браузера.
// Его использует демо-версия сайта, у которой сервера нет. Сборка: npm run demo:parser в папке frontend.
package main

import (
	"syscall/js"
	"time"

	"pocketsecret/quickadd"
)

func main() {
	// quickaddParse(текст, год, месяц 1–12, день, час, минута) → то же, что отвечает POST /api/calendar/parse.
	// Время передаёт браузер: часовых поясов внутри нет, и они не нужны — важны только часы на стене.
	js.Global().Set("quickaddParse", js.FuncOf(func(_ js.Value, a []js.Value) any {
		now := time.Date(a[1].Int(), time.Month(a[2].Int()), a[3].Int(), a[4].Int(), a[5].Int(), 0, 0, time.UTC)
		return object(quickadd.Parse(a[0].String(), now).Answer())
	}))
	select {}
}

// object собирает ответ без encoding/json: с ним файл для браузера заметно тяжелее.
// Пустые поля пропускаются, как в JSON сервера.
func object(a quickadd.Answer) map[string]any {
	tasks := make([]any, len(a.Tasks))
	for i, d := range a.Tasks {
		t := map[string]any{"title": d.Title}
		for k, v := range map[string]string{"date": d.Date, "until": d.Until, "time": d.Time, "after": d.After, "deadline": d.Deadline, "part": d.Part, "color_id": d.ColorID} {
			if v != "" {
				t[k] = v
			}
		}
		for k, v := range map[string]int{"duration": d.Duration, "guess": d.Guess} {
			if v != 0 {
				t[k] = v
			}
		}
		for k, v := range map[string]bool{"flexible": d.Flexible, "day_guess": d.DayGuess, "all_day": d.AllDay, "high": d.High, "follows": d.Follows} {
			if v {
				t[k] = v
			}
		}
		tasks[i] = t
	}
	spans := make([]any, len(a.Spans))
	for i, s := range a.Spans {
		spans[i] = map[string]any{"from": s.From, "to": s.To, "kind": s.Kind}
	}
	out := map[string]any{"ready": a.Ready, "reason": string(a.Reason), "tasks": tasks, "spans": spans}
	if a.Ask != nil {
		out["ask"] = map[string]any{"from": a.Ask.From, "to": a.Ask.To, "date": a.Ask.Date}
	}
	return out
}
