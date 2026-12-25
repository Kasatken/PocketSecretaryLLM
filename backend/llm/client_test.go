package llm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serve(t *testing.T, replies ...func(http.ResponseWriter)) (*Client, *int) {
	t.Helper()
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reply := replies[min(calls, len(replies)-1)]
		calls++
		reply(w)
	}))
	t.Cleanup(srv.Close)
	return New(Options{Key: "key", BaseURL: srv.URL}), &calls
}

func ok(w http.ResponseWriter) { fmt.Fprint(w, `{"choices":[{"message":{"content":"привет"}}]}`) }

func status(code int, body string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) { w.WriteHeader(code); fmt.Fprint(w, body) }
}

func TestChatRetriesOnlyTemporaryErrors(t *testing.T) {
	c, calls := serve(t, status(503, "busy"), ok)
	if out, err := c.Chat(context.Background(), Request{Attempts: 2}); err != nil || out != "привет" || *calls != 2 {
		t.Errorf("после 503 нужен повтор: %q %v, вызовов %d", out, err, *calls)
	}

	c, calls = serve(t, status(402, `{"error":"Insufficient credits for key sk-or-1234"}`))
	_, err := c.Chat(context.Background(), Request{Attempts: 3})
	if !errors.Is(err, ErrRejected) || *calls != 1 {
		t.Errorf("402 повторять бессмысленно: %v, вызовов %d", err, *calls)
	}
	if msg := UserMessage(err); strings.Contains(msg, "sk-or") || strings.Contains(msg, "402") {
		t.Errorf("подробности провайдера не должны попадать к пользователю: %s", msg)
	}
}

func TestChatWithoutKey(t *testing.T) {
	if _, err := New(Options{}).Chat(context.Background(), Request{}); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("без ключа ожидалась ErrNotConfigured, получено %v", err)
	}
}
