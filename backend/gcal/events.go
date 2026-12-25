package gcal

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Служебные поля события (extendedProperties.private).
const (
	propKind     = "pocketsecret_kind"
	propProposal = "pocketsecret_proposal_id"
	kindBreak    = "break"

	breakMark = "☕"
)

// Event — событие календаря в том виде, в каком его получает клиент приложения.
type Event struct {
	ID     string    `json:"id"`
	Title  string    `json:"title"`
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
	AllDay bool      `json:"all_day"`
	// Day и EndDay — даты события на весь день (EndDay не включается). Момент времени для них
	// не годится: полночь UTC в Москве — это уже 03:00, и однодневное событие «занимает» два дня.
	Day        string `json:"day,omitempty"`
	EndDay     string `json:"end_day,omitempty"`
	ColorID    string `json:"color_id,omitempty"`
	Break      bool   `json:"is_break,omitempty"`
	ProposalID string `json:"space_proposal_id,omitempty"`
	Recurring  bool   `json:"recurring,omitempty"`
}

// Draft — событие, которое нужно создать.
type Draft struct {
	Title       string
	Description string
	ColorID     string
	Start, End  time.Time
	TimeZone    string // IANA: в ней Google показывает событие
	AllDay      bool   // берутся только даты Start и End (End не включается)
	Break       bool
	ProposalID  int64
	// Key — от чего произошло событие. Одинаковый ключ — одно и то же событие, сколько бы раз его ни создавали:
	// повтор после обрыва связи или второе нажатие не сделают дубль. Пусто — каждый вызов создаёт новое.
	Key string
}

// Patch — изменения события; nil — поле не трогаем.
type Patch struct {
	Title      *string
	ColorID    *string
	Start, End *time.Time
	TimeZone   string
	// Day, EndDay — новые даты события на весь день (EndDay не включается); с Start и End не сочетаются.
	Day, EndDay string
}

// Created — итог создания одного события.
type Created struct {
	Event Event
	Err   error
}

// List возвращает события, пересекающие промежуток [from, to).
func (c *Client) List(ctx context.Context, acc Account, from, to time.Time) ([]Event, error) {
	q := url.Values{
		"singleEvents": {"true"},
		"orderBy":      {"startTime"},
		"maxResults":   {"2500"},
		"timeMin":      {from.UTC().Format(time.RFC3339)},
		"timeMax":      {to.UTC().Format(time.RFC3339)},
		// Участники, вложения и описания приложению не нужны, а весят они больше всего остального.
		"fields": {"nextPageToken,items(id,summary,start,end,colorId,recurringEventId,extendedProperties/private)"},
	}
	out := []Event{}
	for page := 0; page < 5; page++ {
		var resp struct {
			Items         []rawEvent `json:"items"`
			NextPageToken string     `json:"nextPageToken"`
		}
		if err := c.call(ctx, acc, http.MethodGet, eventsPath, q, nil, &resp); err != nil {
			return nil, err
		}
		for i := range resp.Items {
			if ev, ok := resp.Items[i].event(); ok {
				out = append(out, ev)
			}
		}
		if resp.NextPageToken == "" {
			break
		}
		q.Set("pageToken", resp.NextPageToken)
	}
	return out, nil
}

// Get возвращает одно событие.
func (c *Client) Get(ctx context.Context, acc Account, id string) (Event, error) {
	raw, err := c.get(ctx, acc, id)
	if err != nil {
		return Event{}, err
	}
	if raw.Status == "cancelled" {
		return Event{}, ErrNotFound
	}
	ev, _ := raw.event()
	return ev, nil
}

func (c *Client) get(ctx context.Context, acc Account, id string) (rawEvent, error) {
	var raw rawEvent
	err := c.call(ctx, acc, http.MethodGet, eventsPath+"/"+url.PathEscape(id), nil, nil, &raw)
	return raw, err
}

// Insert создаёт событие. id придумываем сами: если ответ потерялся в сети, повтор
// вернёт 409 вместо второго такого же события.
func (c *Client) Insert(ctx context.Context, acc Account, d Draft) (Event, error) {
	id := newEventID()
	if d.Key != "" {
		id = eventIDFor(d.Key)
	}
	raw, err := c.insert(ctx, acc, d, id)
	if errors.Is(err, errExists) {
		raw, err = c.get(ctx, acc, id)
		if err == nil && raw.Status == "cancelled" { // создавали раньше и удалили, а теперь создают снова
			raw, err = c.insert(ctx, acc, d, newEventID())
		}
	}
	if err != nil {
		return Event{}, err
	}
	ev, ok := raw.event()
	if !ok {
		return Event{}, errors.New("google calendar вернул событие без времени")
	}
	return ev, nil
}

func (c *Client) insert(ctx context.Context, acc Account, d Draft, id string) (rawEvent, error) {
	body := d.body()
	body["id"] = id
	var raw rawEvent
	err := c.call(ctx, acc, http.MethodPost, eventsPath, nil, body, &raw)
	return raw, err
}

// InsertAll создаёт события параллельно, не больше insertParallel сразу. Порядок результата — как в drafts.
func (c *Client) InsertAll(ctx context.Context, acc Account, drafts []Draft) []Created {
	out := make([]Created, len(drafts))
	slots := make(chan struct{}, insertParallel)
	var wg sync.WaitGroup
	for i := range drafts {
		wg.Add(1)
		slots <- struct{}{}
		go func(i int) {
			defer wg.Done()
			defer func() { <-slots }()
			out[i].Event, out[i].Err = c.Insert(ctx, acc, drafts[i])
		}(i)
	}
	wg.Wait()
	return out
}

// Update меняет событие и возвращает его новое состояние.
func (c *Client) Update(ctx context.Context, acc Account, id string, p Patch) (Event, error) {
	body := map[string]any{}
	if p.Title != nil {
		body["summary"] = *p.Title
	}
	if p.ColorID != nil {
		body["colorId"] = *p.ColorID
	}
	// date: null нужен, когда событие на весь день получает конкретное время, — иначе Google отвечает 400.
	if p.Start != nil {
		body["start"] = map[string]any{"dateTime": p.Start.Format(time.RFC3339), "timeZone": p.TimeZone, "date": nil}
	}
	if p.End != nil {
		body["end"] = map[string]any{"dateTime": p.End.Format(time.RFC3339), "timeZone": p.TimeZone, "date": nil}
	}
	if p.Day != "" && p.EndDay != "" {
		body["start"] = map[string]any{"date": p.Day, "dateTime": nil}
		body["end"] = map[string]any{"date": p.EndDay, "dateTime": nil}
	}
	var raw rawEvent
	if err := c.call(ctx, acc, http.MethodPatch, eventsPath+"/"+url.PathEscape(id), nil, body, &raw); err != nil {
		return Event{}, err
	}
	ev, _ := raw.event()
	return ev, nil
}

// Delete удаляет событие. Уже удалённое — ErrNotFound.
func (c *Client) Delete(ctx context.Context, acc Account, id string) error {
	return c.call(ctx, acc, http.MethodDelete, eventsPath+"/"+url.PathEscape(id), nil, nil, nil)
}

// ─── Формат Google ─────────────────────────────────────────────────────────

type rawWhen struct {
	Date     string `json:"date"`
	DateTime string `json:"dateTime"`
}

type rawEvent struct {
	ID               string  `json:"id"`
	Status           string  `json:"status"` // cancelled — удалено, но Google его ещё помнит
	Summary          string  `json:"summary"`
	Start            rawWhen `json:"start"`
	End              rawWhen `json:"end"`
	ColorID          string  `json:"colorId"`
	RecurringEventID string  `json:"recurringEventId"`
	Extended         struct {
		Private map[string]string `json:"private"`
	} `json:"extendedProperties"`
}

func (r *rawEvent) event() (Event, bool) {
	if r.ID == "" {
		return Event{}, false
	}
	ev := Event{
		ID:         r.ID,
		Title:      strings.TrimSpace(r.Summary),
		ColorID:    r.ColorID,
		ProposalID: strings.TrimSpace(r.Extended.Private[propProposal]),
		Recurring:  r.RecurringEventID != "",
	}
	if ev.Title == "" {
		ev.Title = "Без названия"
	}
	ev.Break = r.Extended.Private[propKind] == kindBreak || strings.HasPrefix(ev.Title, breakMark)

	if r.Start.Date != "" {
		start, err := time.Parse(time.DateOnly, r.Start.Date)
		if err != nil {
			return Event{}, false
		}
		end, err := time.Parse(time.DateOnly, r.End.Date)
		if err != nil || !end.After(start) {
			end = start.AddDate(0, 0, 1)
		}
		ev.AllDay, ev.Start, ev.End = true, start, end
		ev.Day, ev.EndDay = start.Format(time.DateOnly), end.Format(time.DateOnly)
		return ev, true
	}
	start, err := time.Parse(time.RFC3339, r.Start.DateTime)
	if err != nil {
		return Event{}, false
	}
	end, err := time.Parse(time.RFC3339, r.End.DateTime)
	if err != nil {
		end = start.Add(time.Hour)
	}
	ev.Start, ev.End = start.UTC(), end.UTC()
	return ev, true
}

func (d Draft) body() map[string]any {
	title := strings.TrimSpace(d.Title)
	private := map[string]string{}
	if d.Break {
		title = breakMark + " " + strings.TrimSpace(strings.TrimLeft(title, breakMark+"\ufe0f "))
		private[propKind] = kindBreak
	}
	if d.ProposalID > 0 {
		private[propProposal] = strconv.FormatInt(d.ProposalID, 10)
	}
	body := map[string]any{"summary": title}
	if d.AllDay {
		body["start"] = map[string]string{"date": d.Start.Format(time.DateOnly)}
		body["end"] = map[string]string{"date": d.End.Format(time.DateOnly)}
	} else {
		body["start"] = map[string]string{"dateTime": d.Start.Format(time.RFC3339), "timeZone": d.TimeZone}
		body["end"] = map[string]string{"dateTime": d.End.Format(time.RFC3339), "timeZone": d.TimeZone}
	}
	if s := strings.TrimSpace(d.Description); s != "" {
		body["description"] = s
	}
	if d.ColorID != "" {
		body["colorId"] = d.ColorID
	}
	if len(private) > 0 {
		body["extendedProperties"] = map[string]any{"private": private}
	}
	return body
}

// eventIDEncoding — алфавит, который Google разрешает в id событий: 0–9 и a–v.
var eventIDEncoding = base32.NewEncoding("0123456789abcdefghijklmnopqrstuv").WithPadding(base32.NoPadding)

// eventIDFor — постоянный id для ключа.
func eventIDFor(key string) string {
	sum := sha256.Sum256([]byte(key))
	return "ps" + eventIDEncoding.EncodeToString(sum[:15])
}

func newEventID() string {
	var b [15]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("нет источника случайных чисел: " + err.Error())
	}
	return "ps" + eventIDEncoding.EncodeToString(b[:])
}
