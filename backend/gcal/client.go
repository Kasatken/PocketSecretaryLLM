// Package gcal — единственное место, где сервер разговаривает с Google Calendar.
//
// Отвечает за то, о чём не должны думать обработчики: кэш access-токенов, повторы при сбоях,
// идемпотентное создание событий и перевод ошибок Google в понятные приложению.
package gcal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
)

const (
	defaultBase = "https://www.googleapis.com/calendar/v3"
	eventsPath  = "/calendars/primary/events"

	requestTimeout = 20 * time.Second
	maxAttempts    = 3
	insertParallel = 4    // сколько событий одного пользователя создаём одновременно
	maxAccounts    = 2000 // сколько аккаунтов держим в кэше токенов
)

// Ошибки, на которые приложение реагирует по-разному.
var (
	// ErrAccess — доступ отозван или его не хватает: пользователю надо переподключить календарь.
	ErrAccess = errors.New("нет доступа к Google Календарю")
	// ErrReadOnly — чужая встреча: менять её может только организатор.
	ErrReadOnly = errors.New("событие может менять только организатор")
	// ErrNotFound — события больше нет.
	ErrNotFound = errors.New("событие не найдено")
	// ErrUnavailable — Google временно не отвечает или просит подождать.
	ErrUnavailable = errors.New("google calendar временно недоступен")

	errExists = errors.New("событие с таким id уже есть")
	// errStale — access-токен не приняли. Часто он просто отозван раньше срока, и новый всё исправит.
	errStale = fmt.Errorf("токен не принят: %w", ErrAccess)
)

// Account — чей календарь.
type Account struct {
	UserID       int64
	RefreshToken string
}

// Client ходит в Google Calendar от имени пользователей. Безопасен для параллельного использования.
type Client struct {
	oauth     *oauth2.Config
	base      string
	transport http.RoundTripper

	mu    sync.Mutex
	users map[int64]*session
}

// session держит access-токен пользователя, пока он не истечёт: без этого каждый запрос
// начинался бы с лишнего обмена refresh-токена.
type session struct {
	refresh string
	http    *http.Client
	used    time.Time
}

// New создаёт клиента.
func New(oauth *oauth2.Config, opts ...Option) *Client {
	c := &Client{oauth: oauth, base: defaultBase, transport: http.DefaultTransport, users: make(map[int64]*session)}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Option настраивает клиента.
type Option func(*Client)

// WithBaseURL подменяет адрес API: для тестов и локальной заглушки.
func WithBaseURL(u string) Option { return func(c *Client) { c.base = strings.TrimSuffix(u, "/") } }

func (c *Client) httpFor(acc Account) *http.Client {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if s := c.users[acc.UserID]; s != nil && s.refresh == acc.RefreshToken {
		s.used = now
		return s.http
	}
	if len(c.users) >= maxAccounts {
		c.evict(now)
	}
	// Контекст источника токенов живёт дольше запроса: токен переиспользуют следующие.
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: c.transport, Timeout: requestTimeout})
	src := c.oauth.TokenSource(ctx, &oauth2.Token{RefreshToken: acc.RefreshToken})
	h := &http.Client{Transport: &oauth2.Transport{Source: src, Base: c.transport}, Timeout: requestTimeout}
	c.users[acc.UserID] = &session{refresh: acc.RefreshToken, http: h, used: now}
	return h
}

// forget убирает сохранённый токен: следующий запрос получит новый.
func (c *Client) forget(acc Account) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.users, acc.UserID)
}

// evict освобождает место: убирает тех, кто не заходил больше часа, а если таких нет — всех.
func (c *Client) evict(now time.Time) {
	for id, s := range c.users {
		if now.Sub(s.used) > time.Hour {
			delete(c.users, id)
		}
	}
	if len(c.users) >= maxAccounts {
		c.users = make(map[int64]*session)
	}
}

// call выполняет запрос с повторами. Повторять безопасно любой из наших запросов:
// чтение, PATCH и DELETE идемпотентны, а создание идёт с заранее известным id.
func (c *Client) call(ctx context.Context, acc Account, method, path string, query url.Values, body, out any) error {
	var payload []byte
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = raw
	}
	u := c.base + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	renewed := false
	for attempt := 1; ; attempt++ {
		err := once(ctx, c.httpFor(acc), method, u, payload, out)
		if errors.Is(err, errStale) && !renewed {
			c.forget(acc)
			renewed = true
			attempt--
			continue
		}
		if err == nil || !errors.Is(err, ErrUnavailable) || attempt == maxAttempts {
			return err
		}
		if !sleep(ctx, backoff(attempt)) {
			return ctx.Err()
		}
	}
}

func once(ctx context.Context, h *http.Client, method, u string, payload []byte, out any) error {
	var body io.Reader
	if payload != nil {
		body = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return err
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := h.Do(req)
	if err != nil {
		var re *oauth2.RetrieveError
		if errors.As(err, &re) {
			if re.ErrorCode == "invalid_grant" || (re.Response != nil && re.Response.StatusCode < 500 && re.Response.StatusCode != http.StatusTooManyRequests) {
				return fmt.Errorf("%w: %s", ErrAccess, re.ErrorCode)
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if err := statusError(resp.StatusCode, raw); err != nil {
		return err
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func statusError(status int, body []byte) error {
	switch {
	case status >= 200 && status < 300:
		return nil
	case status == http.StatusNotFound || status == http.StatusGone:
		return ErrNotFound
	case status == http.StatusConflict:
		return errExists
	case status == http.StatusTooManyRequests || status >= 500:
		return fmt.Errorf("%w: %d", ErrUnavailable, status)
	case status == http.StatusUnauthorized:
		return errStale
	case status == http.StatusForbidden:
		return forbidden(body)
	}
	msg := strings.TrimSpace(string(body))
	if len(msg) > 300 {
		msg = msg[:300]
	}
	return fmt.Errorf("google calendar %d: %s", status, msg)
}

// forbidden разбирает 403: так Google отвечает и на нехватку прав, и на исчерпанную квоту, и на чужую встречу.
// Просить человека «подключить заново» можно только в первом случае.
func forbidden(body []byte) error {
	var resp struct {
		Error struct {
			Errors []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &resp) // не JSON — значит, причины нет
	for _, e := range resp.Error.Errors {
		switch {
		case strings.HasSuffix(e.Reason, "Exceeded"):
			return fmt.Errorf("%w: %s", ErrUnavailable, e.Reason)
		case e.Reason == "forbiddenForNonOrganizer":
			return ErrReadOnly
		}
	}
	return fmt.Errorf("%w: 403", ErrAccess)
}

// backoff — 0,3 с, 0,9 с… со случайным разбросом, чтобы повторы не приходили залпом.
func backoff(attempt int) time.Duration {
	base := 300 * time.Millisecond
	for i := 1; i < attempt; i++ {
		base *= 3
	}
	return base + time.Duration(rand.Int63n(int64(base/2)))
}

func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
