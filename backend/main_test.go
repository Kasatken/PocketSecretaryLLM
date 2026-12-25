package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pocketsecret/config"
	"pocketsecret/security"
)

// server поднимает настоящие маршруты без базы: проверяем то, что должно работать до обращения к ней.
func server(t *testing.T) (*httptest.Server, *security.TokenManager, string) {
	t.Helper()
	uploads := t.TempDir()
	if err := os.MkdirAll(filepath.Join(uploads, "avatars"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		JWTAccessSecret: "a", JWTRefreshSecret: "r", AccessTTL: time.Minute, RefreshTTL: time.Hour, UploadDir: uploads,
		AllowedOrigin: "https://app.test", GoogleClientID: "id", GoogleClientSecret: "s", GoogleRedirectURI: "https://app.test/cb",
	}
	db, err := sql.Open("postgres", "postgres://nobody@127.0.0.1:1/none?sslmode=disable&connect_timeout=1")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	mux := http.NewServeMux()
	wire(ctx, mux, cfg, db) // конфликт маршрутов — паника уже здесь
	srv := httptest.NewServer(mux)
	t.Cleanup(func() { srv.Close(); cancel(); _ = db.Close() })
	return srv, security.NewTokenManager("a", "r", time.Minute, time.Hour), uploads
}

func do(t *testing.T, req *http.Request) (*http.Response, map[string]any) {
	t.Helper()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&body)
	return resp, body
}

func TestPrivateRoutesRequireLogin(t *testing.T) {
	srv, _, _ := server(t)
	for _, route := range []string{
		"GET /api/calendar/events", "POST /api/calendar/events", "POST /api/calendar/parse", "POST /api/calendar/smart-task",
		"PATCH /api/calendar/events/x", "DELETE /api/calendar/events/x/complete", "GET /api/spaces", "GET /api/space-invites/abc",
		"DELETE /api/spaces/1/members/2", "GET /api/reports/weekly", "POST /api/backlog/ideas/x/schedule", "GET /api/auth/me/stats",
	} {
		method, path, _ := strings.Cut(route, " ")
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader("{}"))
		if resp, _ := do(t, req); resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s без входа: %d, ожидалось 401", route, resp.StatusCode)
		}
	}
}

func TestParseEndpoint(t *testing.T) {
	srv, tokens, _ := server(t)
	access, _, _ := tokens.IssueAccessToken(1)
	req, _ := http.NewRequest("POST", srv.URL+"/api/calendar/parse",
		strings.NewReader(`{"text":"завтра в 15:00 созвон с Аней на полчаса","tz":"Asia/Yekaterinburg"}`))
	req.Header.Set("Authorization", "Bearer "+access)
	resp, body := do(t, req)
	if resp.StatusCode != 200 || body["ready"] != true {
		t.Fatalf("%d %v", resp.StatusCode, body)
	}
	task := body["tasks"].([]any)[0].(map[string]any)
	if task["title"] != "Созвон с Аней" || task["time"] != "15:00" || task["duration"] != float64(30) {
		t.Errorf("дело: %v", task)
	}
}

// Попробовать ввод на главной можно без регистрации, но длинный текст режется, а частые запросы упираются в предел.
func TestTryWithoutLogin(t *testing.T) {
	srv, _, _ := server(t)
	try := func(text string) (*http.Response, map[string]any) {
		payload, _ := json.Marshal(map[string]string{"text": text, "tz": "Europe/Moscow"})
		req, _ := http.NewRequest("POST", srv.URL+"/api/try", strings.NewReader(string(payload)))
		req.Header.Set("X-Forwarded-For", "203.0.113.7")
		return do(t, req)
	}
	if resp, body := try("завтра в 15:00 созвон"); resp.StatusCode != http.StatusOK || body["ready"] != true {
		t.Fatalf("гость не может попробовать ввод: %d %v", resp.StatusCode, body)
	}
	if resp, _ := try(strings.Repeat("купить молоко ", 400)); resp.StatusCode != http.StatusOK {
		t.Errorf("длинный текст: %d", resp.StatusCode)
	}
	last := 0
	for i := 0; i < 130; i++ {
		resp, _ := try("молоко")
		last = resp.StatusCode
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("предел для гостей не сработал: %d", last)
	}
}

// Ссылка «Подключить» открывается как страница: без входа человек должен увидеть вход, а не слово unauthorized.
func TestGoogleStartRedirects(t *testing.T) {
	srv, tokens, _ := server(t)
	start := func(cookie string) string {
		req, _ := http.NewRequest("GET", srv.URL+"/api/auth/google/start", nil)
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "refresh_token", Value: cookie})
		}
		resp, _ := do(t, req)
		return resp.Header.Get("Location")
	}
	if to := start(""); to != "https://app.test/login" {
		t.Errorf("гость попал на %q", to)
	}
	session, _, _ := tokens.IssueRefreshToken(1)
	if to := start(session); !strings.HasPrefix(to, "https://accounts.google.com/") {
		t.Errorf("вошедший попал на %q", to)
	}
}

func TestAvatarsAreNotListed(t *testing.T) {
	srv, _, uploads := server(t)
	if err := os.WriteFile(filepath.Join(uploads, "avatars", "7_abc.png"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	get := func(path string) int {
		req, _ := http.NewRequest("GET", srv.URL+path, nil)
		resp, _ := do(t, req)
		return resp.StatusCode
	}
	if code := get("/api/static/avatars/"); code != http.StatusNotFound {
		t.Errorf("список фото доступен всем: %d", code)
	}
	if code := get("/api/static/avatars/7_abc.png"); code != http.StatusOK {
		t.Errorf("фото по точному имени должно открываться: %d", code)
	}
}

// Злоумышленник начинает привязку в своём аккаунте и присылает ссылку жертве: завершить её в чужом браузере нельзя.
func TestGoogleCallbackChecksWhoStarted(t *testing.T) {
	srv, tokens, _ := server(t)
	state, _ := tokens.IssueGoogleOAuthState(1)
	victim, _, _ := tokens.IssueRefreshToken(2)
	for name, cookie := range map[string]string{"чужая сессия": victim, "без сессии": "", "state вместо сессии": state} {
		req, _ := http.NewRequest("GET", srv.URL+"/api/auth/google/callback?code=x&state="+state, nil)
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "refresh_token", Value: cookie})
		}
		resp, _ := do(t, req)
		if to := resp.Header.Get("Location"); !strings.Contains(to, "bad_state") {
			t.Errorf("%s: перенаправление на %q, ожидался отказ", name, to)
		}
	}
}
