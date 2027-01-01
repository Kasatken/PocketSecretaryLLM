package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"pocketsecret/config"
	"pocketsecret/migrations"
)

// Вход и удаление аккаунта проверяются на настоящем PostgreSQL: правила живут и в коде, и в связях таблиц.
// Адрес базы — TEST_DATABASE_URL; без него эти тесты пропускаются. Каждый тест работает в своей схеме.

const calendarScope = "openid email profile https://www.googleapis.com/auth/calendar.events"

// persona — кто сидит за окном Google и на что он согласился.
type persona struct {
	Sub, Email, Name, Domain string
	Unverified               bool
	Scope                    string // пусто — согласен на всё
	Refresh                  string // Google присылает его только вместе с согласием
}

type live struct {
	*httptest.Server
	t       *testing.T
	db      *sql.DB
	uploads string

	mu      sync.Mutex
	people  map[string]persona // код из адреса возврата → человек
	revoked []string
}

func liveServer(t *testing.T) *live {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("нет TEST_DATABASE_URL")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1) // search_path живёт в соединении
	schema := fmt.Sprintf("test_%d", time.Now().UnixNano())
	for _, q := range []string{"CREATE SCHEMA " + schema, "SET search_path TO " + schema} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := migrations.Run(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	l := &live{t: t, db: db, uploads: t.TempDir(), people: map[string]persona{}}
	if err := os.MkdirAll(filepath.Join(l.uploads, "avatars"), 0o755); err != nil {
		t.Fatal(err)
	}
	google := httptest.NewServer(http.HandlerFunc(l.google))
	ctx, cancel := context.WithCancel(context.Background())
	mux := http.NewServeMux()
	wire(ctx, mux, config.Config{
		JWTAccessSecret: "a", JWTRefreshSecret: "r", AccessTTL: time.Minute, RefreshTTL: time.Hour, UploadDir: l.uploads,
		AllowedOrigin: "https://app.test", GoogleClientID: "id", GoogleClientSecret: "s", GoogleRedirectURI: "https://app.test/cb",
		GoogleStubURL: google.URL, TokenEncryptionKey: bytes.Repeat([]byte{7}, 32),
	}, db)
	l.Server = httptest.NewServer(mux)
	t.Cleanup(func() {
		l.Close()
		google.Close()
		cancel()
		_, _ = db.Exec("DROP SCHEMA " + schema + " CASCADE")
		_ = db.Close()
	})
	return l
}

// google — заглушка Google: обмен кода, сведения о человеке и отзыв доступа.
func (l *live) google(w http.ResponseWriter, r *http.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	_ = r.ParseForm()
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/token":
		p, ok := l.people[r.Form.Get("code")]
		if !ok {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		scope := p.Scope
		if scope == "" {
			scope = calendarScope
		}
		out := map[string]any{"access_token": r.Form.Get("code"), "token_type": "Bearer", "expires_in": 3600, "scope": scope}
		if p.Refresh != "" {
			out["refresh_token"] = p.Refresh
		}
		_ = json.NewEncoder(w).Encode(out)
	case "/oauth2/v3/userinfo":
		p := l.people[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
		_ = json.NewEncoder(w).Encode(map[string]any{"sub": p.Sub, "email": p.Email, "email_verified": !p.Unverified, "name": p.Name, "hd": p.Domain})
	case "/revoke":
		l.revoked = append(l.revoked, r.Form.Get("token"))
	default:
		http.NotFound(w, r)
	}
}

// browser — один браузер: помнит cookie и токен.
type browser struct {
	*live
	cookies map[string]string
	access  string
}

func (l *live) browser() *browser { return &browser{live: l, cookies: map[string]string{}} }

func (b *browser) call(method, path string, body any) (*http.Response, map[string]any) {
	b.t.Helper()
	raw, _ := json.Marshal(body)
	req, err := http.NewRequest(method, b.URL+path, bytes.NewReader(raw))
	if err != nil {
		b.t.Fatal(err)
	}
	for k, v := range b.cookies {
		req.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	if b.access != "" {
		req.Header.Set("Authorization", "Bearer "+b.access)
	}
	resp, out := do(b.t, req)
	for _, c := range resp.Cookies() {
		if c.MaxAge < 0 {
			delete(b.cookies, c.Name)
		} else {
			b.cookies[c.Name] = c.Value
		}
	}
	if token, ok := out["access_token"].(string); ok {
		b.access = token
	}
	return resp, out
}

func (b *browser) register(email, password string) int64 {
	b.t.Helper()
	resp, out := b.call("POST", "/api/auth/register", map[string]string{"email": email, "password": password, "display_name": "Человек"})
	if resp.StatusCode != http.StatusOK {
		b.t.Fatalf("регистрация %s: %d", email, resp.StatusCode)
	}
	return userID(out)
}

func userID(out map[string]any) int64 {
	u, _ := out["user"].(map[string]any)
	id, _ := u["id"].(float64)
	return int64(id)
}

// google проходит вход через Google и возвращает параметры страницы, на которую попал человек.
func (b *browser) loginWithGoogle(query string, p persona) url.Values {
	b.t.Helper()
	return b.throughGoogle("/api/auth/google/login"+query, p)
}

func (b *browser) throughGoogle(start string, p persona) url.Values {
	b.t.Helper()
	resp, _ := b.call("GET", start, nil)
	to, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || to.Query().Get("state") == "" {
		b.t.Fatalf("%s не увёл в Google: %q", start, to)
	}
	code := fmt.Sprintf("code-%d", time.Now().UnixNano())
	b.mu.Lock()
	b.people[code] = p
	b.mu.Unlock()
	resp, _ = b.call("GET", "/api/auth/google/callback?"+url.Values{"code": {code}, "state": {to.Query().Get("state")}}.Encode(), nil)
	back, _ := url.Parse(resp.Header.Get("Location"))
	return back.Query()
}

// session обновляет вход по cookie: 0 — не вошли.
func (b *browser) session() int64 {
	b.t.Helper()
	_, out := b.call("POST", "/api/auth/refresh", nil)
	return userID(out)
}

func (l *live) count(query string, args ...any) (n int) {
	l.t.Helper()
	if err := l.db.QueryRow(query, args...).Scan(&n); err != nil {
		l.t.Fatal(err)
	}
	return n
}

func (l *live) exec(query string, args ...any) {
	l.t.Helper()
	if _, err := l.db.Exec(query, args...); err != nil {
		l.t.Fatal(err)
	}
}

// ─── Вход через Google ─────────────────────────────────────────────────────

func TestGoogleSignUp(t *testing.T) {
	l := liveServer(t)
	b := l.browser()
	anya := persona{Sub: "g-anya", Email: "Anya@gmail.com", Name: "Аня", Refresh: "refresh-1"}

	// Без согласия на обработку данных аккаунт не появляется: человека ведут на форму регистрации.
	if got := b.loginWithGoogle("?tz=Asia/Yekaterinburg", anya); got.Get("reason") != "no_account" || !got.Has("new") {
		t.Errorf("без согласий: %v", got)
	}
	if n := l.count("SELECT COUNT(*) FROM users"); n != 0 {
		t.Fatalf("аккаунт создан без согласий: %d", n)
	}

	if got := b.loginWithGoogle("?new=1&tz=Asia/Yekaterinburg", anya); got.Get("google") != "in" {
		t.Fatalf("регистрация: %v", got)
	}
	_, out := b.call("POST", "/api/auth/refresh", nil)
	u := out["user"].(map[string]any)
	if u["email"] != "anya@gmail.com" || u["display_name"] != "Аня" || u["timezone"] != "Asia/Yekaterinburg" || u["has_password"] != false {
		t.Errorf("новый аккаунт: %v", u)
	}
	if _, st := b.call("GET", "/api/auth/google/status", nil); st["linked"] != true {
		t.Errorf("календарь не подключился: %v", st)
	}

	// В следующий раз согласия Google не спрашивает и refresh-токен не присылает: прежний должен уцелеть.
	stored := func() (s string) {
		_ = l.db.QueryRow("SELECT refresh_token FROM user_google_calendar").Scan(&s)
		return s
	}
	before := stored()
	if !strings.HasPrefix(before, "enc:") {
		t.Errorf("токен лежит открыто: %q", before)
	}
	anya.Refresh = ""
	again := l.browser()
	if got := again.loginWithGoogle("", anya); got.Get("google") != "in" || again.session() != userID(out) {
		t.Errorf("повторный вход: %v", got)
	}
	if stored() != before {
		t.Error("повторный вход потерял доступ к календарю")
	}
	if resp, _ := l.browser().call("POST", "/api/auth/login", map[string]string{"email": "anya@gmail.com", "password": "password"}); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("вход по паролю без пароля: %d", resp.StatusCode)
	}
}

func TestGoogleLoginWithoutCalendar(t *testing.T) {
	l := liveServer(t)
	b := l.browser()
	got := b.loginWithGoogle("?new=1", persona{Sub: "g", Email: "a@gmail.com", Name: "Аня", Scope: "openid email profile", Refresh: "r"})
	if got.Get("google") != "in" || b.session() == 0 {
		t.Fatalf("снятая галочка с календаря не должна мешать войти: %v", got)
	}
	if _, st := b.call("GET", "/api/auth/google/status", nil); st["linked"] != false {
		t.Errorf("календарь без разрешения считается подключённым: %v", st)
	}
}

// Кто-то занял чужую почту и ждёт, пока владелец придёт через Google и подключит календарь.
func TestGoogleTakesAccountFromSquatter(t *testing.T) {
	l := liveServer(t)
	squatter := l.browser()
	id := squatter.register("victim@gmail.com", "squatter-password")
	time.Sleep(1100 * time.Millisecond) // время выдачи токенов хранится с точностью до секунды

	owner := l.browser()
	got := owner.loginWithGoogle("?new=1", persona{Sub: "g-victim", Email: "victim@gmail.com", Name: "Владелец", Refresh: "r"})
	if got.Get("google") != "in" || got.Get("reason") != "password_reset" || owner.session() != id {
		t.Fatalf("владелец не попал в аккаунт: %v", got)
	}
	if resp, _ := squatter.call("GET", "/api/calendar/events?timeMin=x", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("access-токен занявшего ещё действует: %d", resp.StatusCode)
	}
	if squatter.session() != 0 {
		t.Error("сессия занявшего ещё продлевается")
	}
	if got := squatter.throughGoogleStale(); got != "bad_state" {
		t.Errorf("занявший может привязать свой календарь: %q", got)
	}
	if resp, _ := l.browser().call("POST", "/api/auth/login", map[string]string{"email": "victim@gmail.com", "password": "squatter-password"}); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("пароль занявшего ещё подходит: %d", resp.StatusCode)
	}
	if owner.session() != id {
		t.Error("владельца выбросило вместе с занявшим")
	}
}

// throughGoogleStale пробует привязать календарь с отозванной сессией.
func (b *browser) throughGoogleStale() string {
	return b.throughGoogle("/api/auth/google/start", persona{Sub: "g-evil", Email: "evil@gmail.com", Refresh: "r"}).Get("reason")
}

// Не отдаём аккаунт, если за почту никто не ручается или в нём уже чужой календарь.
func TestGoogleDoesNotTakeForeignAccount(t *testing.T) {
	l := liveServer(t)
	l.browser().register("someone@yandex.ru", "password-1")
	if got := l.browser().loginWithGoogle("?new=1", persona{Sub: "g1", Email: "someone@yandex.ru", Refresh: "r"}); got.Get("reason") != "email_taken" {
		t.Errorf("почта не от Google: %v", got)
	}

	linked := l.browser()
	linked.register("work@gmail.com", "password-2")
	if got := linked.throughGoogle("/api/auth/google/start", persona{Sub: "g-other", Email: "other@gmail.com", Refresh: "r"}); got.Get("google") != "connected" {
		t.Fatalf("привязка: %v", got)
	}
	if got := l.browser().loginWithGoogle("?new=1", persona{Sub: "g2", Email: "work@gmail.com", Refresh: "r"}); got.Get("reason") != "email_taken" {
		t.Errorf("в аккаунте чужой календарь: %v", got)
	}
	if got := l.browser().loginWithGoogle("?new=1", persona{Sub: "g3", Email: "fresh@gmail.com", Unverified: true}); got.Get("reason") != "no_email" {
		t.Errorf("неподтверждённая почта: %v", got)
	}
}

// Забыл пароль, но календарь подключал: Google пускает в тот же аккаунт, даже если почта другая.
func TestGoogleLoginByLinkedCalendar(t *testing.T) {
	l := liveServer(t)
	b := l.browser()
	id := b.register("me@mail.ru", "forgotten-password")
	me := persona{Sub: "g-me", Email: "me@gmail.com", Refresh: "r"}
	b.throughGoogle("/api/auth/google/start", me)

	other := l.browser()
	if got := other.loginWithGoogle("", me); got.Get("google") != "in" || got.Has("reason") || other.session() != id {
		t.Errorf("вход по подключённому календарю: %v", got)
	}
	if resp, _ := l.browser().call("POST", "/api/auth/login", map[string]string{"email": "me@mail.ru", "password": "forgotten-password"}); resp.StatusCode != http.StatusOK {
		t.Errorf("пароль владельца не должен меняться: %d", resp.StatusCode)
	}
}

// Злоумышленник присылает ссылку, которая завершает его вход: чужой браузер её не примет.
func TestGoogleLoginBelongsToBrowser(t *testing.T) {
	l := liveServer(t)
	attacker, victim := l.browser(), l.browser()
	resp, _ := attacker.call("GET", "/api/auth/google/login?new=1", nil)
	to, _ := url.Parse(resp.Header.Get("Location"))
	l.people["evil"] = persona{Sub: "g-evil", Email: "evil@gmail.com", Name: "Зло", Refresh: "r"}
	open := func(what string) {
		resp, _ := victim.call("GET", "/api/auth/google/callback?code=evil&state="+to.Query().Get("state"), nil)
		if where := resp.Header.Get("Location"); !strings.Contains(where, "bad_state") || victim.cookies["refresh_token"] != "" {
			t.Errorf("%s: жертва вошла в чужой аккаунт: %q", what, where)
		}
	}
	open("в браузере ничего нет")
	victim.call("GET", "/api/auth/google/login", nil)
	open("жертва сама начала входить")
}

// ─── Удаление аккаунта ─────────────────────────────────────────────────────

func TestDeleteAccount(t *testing.T) {
	l := liveServer(t)
	b := l.browser()
	id := b.register("leaving@mail.ru", "password-1")
	b.throughGoogle("/api/auth/google/start", persona{Sub: "g-leaving", Email: "leaving@gmail.com", Refresh: "refresh-of-leaving"})

	friend, late := l.browser().register("friend@mail.ru", "password-2"), l.browser().register("late@mail.ru", "password-3")
	space := func(name string) (sid int64) {
		_, out := b.call("POST", "/api/spaces", map[string]string{"name": name})
		return int64(out["space"].(map[string]any)["id"].(float64))
	}
	shared, alone := space("Ремонт"), space("Моё")
	l.exec("INSERT INTO space_members (space_id, user_id, role, share_access, created_at) VALUES ($1, $2, 'observer', 'view_only', NOW() + interval '1 hour')", shared, friend)
	l.exec("INSERT INTO space_members (space_id, user_id, role, share_access, created_at) VALUES ($1, $2, 'member', 'partial', NOW() + interval '2 hours')", shared, late)
	l.exec("INSERT INTO smart_task_jobs (user_id, status) VALUES ($1, 'running')", id) // раньше запрещала удаление
	b.call("POST", "/api/backlog/ideas", map[string]string{"body": "идея"})
	photo := filepath.Join(l.uploads, "avatars", fmt.Sprintf("%d_abc.png", id))
	if err := os.WriteFile(photo, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	l.exec("UPDATE users SET avatar_url = $2 WHERE id = $1", id, "/api/static/avatars/"+filepath.Base(photo))

	if resp, out := b.call("DELETE", "/api/auth/me", map[string]string{"password": "не тот"}); resp.StatusCode != http.StatusForbidden || out["error"] != "wrong_password" {
		t.Fatalf("неверный пароль: %d %v", resp.StatusCode, out)
	}
	if b.session() != id {
		t.Fatal("после неверного пароля аккаунт должен остаться")
	}
	cookie := b.cookies["refresh_token"]
	if resp, out := b.call("DELETE", "/api/auth/me", map[string]string{"password": "password-1"}); resp.StatusCode != http.StatusOK {
		t.Fatalf("удаление: %d %v", resp.StatusCode, out)
	}

	if n := l.count("SELECT COUNT(*) FROM users WHERE id = $1", id); n != 0 {
		t.Error("пользователь остался в базе")
	}
	for _, table := range []string{"user_google_calendar", "user_backlog_idea", "smart_task_jobs", "space_members"} {
		if n := l.count("SELECT COUNT(*) FROM "+table+" WHERE user_id = $1", id); n != 0 {
			t.Errorf("%s: осталось %d", table, n)
		}
	}
	if _, err := os.Stat(photo); !os.IsNotExist(err) {
		t.Error("фото осталось на диске")
	}
	if len(l.revoked) != 1 || l.revoked[0] != "refresh-of-leaving" {
		t.Errorf("доступ Google не отозван: %v", l.revoked)
	}
	if b.cookies["refresh_token"] != "" {
		t.Error("cookie осталась в браузере")
	}
	if resp, _ := b.call("GET", "/api/backlog/ideas", nil); resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("токен удалённого аккаунта действует: %d", resp.StatusCode)
	}
	b.cookies["refresh_token"] = cookie
	if b.session() != 0 {
		t.Error("сессия удалённого аккаунта продлилась")
	}

	// Общее пространство досталось тому, кто вступил раньше; личное ушло вместе с аккаунтом.
	if n := l.count("SELECT COUNT(*) FROM spaces s JOIN space_members m ON m.space_id = s.id AND m.user_id = s.created_by WHERE s.id = $1 AND s.created_by = $2 AND m.role = 'coordinator' AND m.share_access = 'full'", shared, friend); n != 1 {
		t.Error("общее пространство не перешло к участнику")
	}
	if n := l.count("SELECT COUNT(*) FROM spaces WHERE id = $1", alone); n != 0 {
		t.Error("пустое пространство осталось")
	}
}

// У вошедшего через Google пароля нет: удаление его не спрашивает, а потом можно прийти заново.
func TestDeleteGoogleAccountAndReturn(t *testing.T) {
	l := liveServer(t)
	b := l.browser()
	p := persona{Sub: "g", Email: "a@gmail.com", Name: "Аня", Refresh: "r"}
	b.loginWithGoogle("?new=1", p)
	first := b.session()
	if resp, out := b.call("DELETE", "/api/auth/me", map[string]string{}); resp.StatusCode != http.StatusOK {
		t.Fatalf("удаление: %d %v", resp.StatusCode, out)
	}
	again := l.browser()
	if got := again.loginWithGoogle("?new=1", p); got.Get("google") != "in" {
		t.Fatalf("возвращение: %v", got)
	}
	if id := again.session(); id == 0 || id == first {
		t.Errorf("ожидался новый аккаунт: был %d, стал %d", first, id)
	}
}
