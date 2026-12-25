package gcal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/oauth2"
)

// fakeGoogle — минимальный Google: выдаёт токены и хранит события.
type fakeGoogle struct {
	*httptest.Server
	tokens   atomic.Int32 // сколько раз меняли refresh-токен
	inflight atomic.Int32
	peak     atomic.Int32
	fail     atomic.Int32 // сколько следующих запросов к API ответят 503
	lose     atomic.Bool  // событие создать, но ответ «потерять»
	stale    atomic.Int32 // сколько следующих запросов отвергнут access-токен
	forbid   atomic.Value // причина 403 для PATCH
	mu       sync.Mutex
	events   map[string]map[string]any
	revoked  bool
}

func newFakeGoogle(t *testing.T) (*fakeGoogle, *Client) {
	t.Helper()
	g := &fakeGoogle{events: map[string]map[string]any{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, _ *http.Request) {
		g.tokens.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if g.revoked {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":"invalid_grant"}`)
			return
		}
		fmt.Fprint(w, `{"access_token":"ya29.test","token_type":"Bearer","expires_in":3600}`)
	})
	mux.HandleFunc("GET "+eventsPath, func(w http.ResponseWriter, _ *http.Request) {
		if g.broken(w) {
			return
		}
		fmt.Fprint(w, `{"items":[
			{"id":"a","summary":"Созвон","start":{"dateTime":"2026-12-26T15:00:00+03:00"},"end":{"dateTime":"2026-12-26T15:30:00+03:00"},"colorId":"5"},
			{"id":"b","summary":"День рождения","start":{"date":"2026-12-28"},"end":{"date":"2026-12-29"}},
			{"id":"c","summary":"☕ Чай","start":{"dateTime":"2026-12-26T16:00:00+03:00"},"end":{"dateTime":"2026-12-26T16:10:00+03:00"}},
			{"id":"","summary":"битое"}]}`)
	})
	mux.HandleFunc("PATCH "+eventsPath+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		if g.forbid.Load() == nil { // показываем, что именно нам прислали
			ev := map[string]any{}
			_ = json.NewDecoder(r.Body).Decode(&ev)
			ev["id"] = r.PathValue("id")
			_ = json.NewEncoder(w).Encode(ev)
			return
		}
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprintf(w, `{"error":{"code":403,"errors":[{"domain":"calendar","reason":%q}]}}`, g.forbid.Load())
	})
	mux.HandleFunc("GET "+eventsPath+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		ev, ok := g.events[r.PathValue("id")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(ev)
	})
	mux.HandleFunc("POST "+eventsPath, func(w http.ResponseWriter, r *http.Request) {
		n := g.inflight.Add(1)
		defer g.inflight.Add(-1)
		for p := g.peak.Load(); n > p && !g.peak.CompareAndSwap(p, n); p = g.peak.Load() {
		}
		time.Sleep(5 * time.Millisecond)
		if g.broken(w) {
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var ev map[string]any
		_ = json.Unmarshal(raw, &ev)
		id := ev["id"].(string)
		g.mu.Lock()
		_, exists := g.events[id]
		if !exists {
			g.events[id] = ev
		}
		g.mu.Unlock()
		if exists {
			w.WriteHeader(http.StatusConflict)
			return
		}
		if g.lose.CompareAndSwap(true, false) {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		_ = json.NewEncoder(w).Encode(ev)
	})
	g.Server = httptest.NewServer(mux)
	t.Cleanup(g.Close)
	client := New(&oauth2.Config{ClientID: "id", ClientSecret: "secret", Endpoint: oauth2.Endpoint{TokenURL: g.URL + "/token"}}, WithBaseURL(g.URL))
	return g, client
}

func (g *fakeGoogle) broken(w http.ResponseWriter) bool {
	if g.stale.Load() > 0 {
		g.stale.Add(-1)
		w.WriteHeader(http.StatusUnauthorized)
		return true
	}
	if g.fail.Load() > 0 {
		g.fail.Add(-1)
		w.WriteHeader(http.StatusServiceUnavailable)
		return true
	}
	return false
}

var acc = Account{UserID: 1, RefreshToken: "refresh"}

func draft(title string) Draft {
	start := time.Date(2026, 12, 26, 15, 0, 0, 0, time.FixedZone("MSK", 3*3600))
	return Draft{Title: title, Start: start, End: start.Add(time.Hour), TimeZone: "Europe/Moscow"}
}

func TestListMapsEvents(t *testing.T) {
	_, c := newFakeGoogle(t)
	got, err := c.List(context.Background(), acc, time.Now(), time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("ожидалось 3 события, получено %d", len(got))
	}
	if got[0].Start.Format(time.RFC3339) != "2026-12-26T12:00:00Z" || got[0].ColorID != "5" {
		t.Errorf("обычное событие: %+v", got[0])
	}
	if !got[1].AllDay || got[1].Day != "2026-12-28" || got[1].EndDay != "2026-12-29" {
		t.Errorf("событие на весь день должно нести даты, а не только моменты: %+v", got[1])
	}
	if !got[2].Break {
		t.Errorf("перерыв не распознан: %+v", got[2])
	}
}

func TestAccessTokenIsReused(t *testing.T) {
	g, c := newFakeGoogle(t)
	for i := 0; i < 5; i++ {
		if _, err := c.List(context.Background(), acc, time.Now(), time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if n := g.tokens.Load(); n != 1 {
		t.Errorf("токен обменяли %d раз на 5 запросов, достаточно одного", n)
	}
	// Переподключил календарь — старый токен больше не годится.
	if _, err := c.List(context.Background(), Account{UserID: 1, RefreshToken: "new"}, time.Now(), time.Now()); err != nil {
		t.Fatal(err)
	}
	if n := g.tokens.Load(); n != 2 {
		t.Errorf("после смены refresh-токена обменов %d, ожидалось 2", n)
	}
}

func TestRetriesTemporaryErrors(t *testing.T) {
	g, c := newFakeGoogle(t)
	g.fail.Store(1)
	if _, err := c.List(context.Background(), acc, time.Now(), time.Now()); err != nil {
		t.Errorf("один сбой 503 должен пережиться повтором: %v", err)
	}
}

// Google создал событие, но ответ до нас не дошёл: повтор не должен создать дубль.
func TestInsertIsIdempotent(t *testing.T) {
	g, c := newFakeGoogle(t)
	g.lose.Store(true)
	ev, err := c.Insert(context.Background(), acc, draft("Созвон"))
	if err != nil {
		t.Fatal(err)
	}
	if ev.Title != "Созвон" || len(g.events) != 1 {
		t.Errorf("событий создано %d (%+v), ожидалось одно", len(g.events), ev)
	}
}

// Два нажатия «Принять» и повтор после обрыва приходят отдельными запросами — ключ делает их одним событием.
func TestInsertWithKeyMakesOneEvent(t *testing.T) {
	g, c := newFakeGoogle(t)
	d := draft("Замер кухни")
	d.Key = "proposal:7"
	first, err := c.Insert(context.Background(), acc, d)
	if err != nil {
		t.Fatal(err)
	}
	again, err := c.Insert(context.Background(), acc, d)
	if err != nil || again.ID != first.ID || len(g.events) != 1 {
		t.Errorf("повтор создал второе событие: %v, событий %d", err, len(g.events))
	}
	// Событие удалили, а потом попросили создать снова: старый id у Google ещё занят, но дело должно появиться.
	g.mu.Lock()
	g.events[first.ID]["status"] = "cancelled"
	g.mu.Unlock()
	if back, err := c.Insert(context.Background(), acc, d); err != nil || back.ID == first.ID || back.Title != "Замер кухни" {
		t.Errorf("после удаления событие не создалось заново: %+v %v", back, err)
	}
}

// Токен отозвали раньше срока: новый всё исправит, просить человека переподключиться рано.
func TestStaleTokenIsRenewed(t *testing.T) {
	g, c := newFakeGoogle(t)
	g.stale.Store(1)
	if _, err := c.List(context.Background(), acc, time.Now(), time.Now()); err != nil || g.tokens.Load() != 2 {
		t.Errorf("err=%v, обменов токена %d — ожидались успех и 2", err, g.tokens.Load())
	}
	g.stale.Store(10)
	if _, err := c.List(context.Background(), acc, time.Now(), time.Now()); !errors.Is(err, ErrAccess) {
		t.Errorf("если не помог и новый токен, доступа действительно нет: %v", err)
	}
}

func TestUpdateMovesAllDayEvent(t *testing.T) {
	_, c := newFakeGoogle(t)
	ev, err := c.Update(context.Background(), acc, "id", Patch{Day: "2026-12-28", EndDay: "2026-12-29"})
	if err != nil || !ev.AllDay || ev.Day != "2026-12-28" || ev.EndDay != "2026-12-29" {
		t.Errorf("событие на весь день должно остаться таким и сменить дату: %+v, %v", ev, err)
	}
}

func TestForbiddenReasons(t *testing.T) {
	g, c := newFakeGoogle(t)
	title := "x"
	for reason, want := range map[string]error{
		"forbiddenForNonOrganizer": ErrReadOnly, "quotaExceeded": ErrUnavailable,
		"userRateLimitExceeded": ErrUnavailable, "insufficientPermissions": ErrAccess,
	} {
		g.forbid.Store(reason)
		if _, err := c.Update(context.Background(), acc, "id", Patch{Title: &title}); !errors.Is(err, want) {
			t.Errorf("403 %s: %v, ожидалось %v", reason, err, want)
		}
	}
}

func TestInsertAllKeepsOrderAndLimit(t *testing.T) {
	g, c := newFakeGoogle(t)
	var drafts []Draft
	for i := 0; i < 10; i++ {
		drafts = append(drafts, draft(fmt.Sprintf("Дело %d", i)))
	}
	for i, r := range c.InsertAll(context.Background(), acc, drafts) {
		if r.Err != nil || r.Event.Title != fmt.Sprintf("Дело %d", i) {
			t.Errorf("позиция %d: %q, ошибка %v", i, r.Event.Title, r.Err)
		}
	}
	if p := g.peak.Load(); p > insertParallel || p < 2 {
		t.Errorf("одновременно создавалось %d событий, ожидалось от 2 до %d", p, insertParallel)
	}
}

func TestRevokedAccess(t *testing.T) {
	g, c := newFakeGoogle(t)
	g.revoked = true
	if _, err := c.List(context.Background(), acc, time.Now(), time.Now()); !errors.Is(err, ErrAccess) {
		t.Errorf("отозванный доступ должен давать ErrAccess, получено %v", err)
	}
}

func TestDraftBody(t *testing.T) {
	d := draft("Чай")
	d.Break = true
	if got := d.body()["summary"]; got != "☕ Чай" {
		t.Errorf("перерыв: %v", got)
	}
	d = draft("Отпуск")
	d.AllDay, d.End = true, d.Start.AddDate(0, 0, 1)
	raw, _ := json.Marshal(d.body())
	if s := string(raw); !strings.Contains(s, `"start":{"date":"2026-12-26"}`) || !strings.Contains(s, `"end":{"date":"2026-12-27"}`) {
		t.Errorf("событие на весь день: %s", s)
	}
}
