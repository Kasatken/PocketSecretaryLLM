// Package llm — клиент языковой модели. По умолчанию OpenRouter, но подходит любой сервер
// с API в формате OpenAI, в том числе своя модель на этой же машине.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	defaultBase = "https://openrouter.ai/api/v1"
	callTimeout = 90 * time.Second
)

// Ошибки, которые вызывающий код различает.
var (
	// ErrNotConfigured — на сервере не задан ключ.
	ErrNotConfigured = errors.New("ключ OpenRouter не задан")
	// ErrBusy — провайдер перегружен, не отвечает или просит подождать.
	ErrBusy = errors.New("модель временно недоступна")
	// ErrRejected — провайдер отклонил запрос: ключ, баланс или параметры.
	ErrRejected = errors.New("провайдер отклонил запрос")
	// ErrEmpty — модель ничего не ответила.
	ErrEmpty = errors.New("пустой ответ модели")
	// ErrCut — ответ оборвался на пределе токенов. Начало возвращается вместе с ошибкой: связный текст
	// ещё пригодится, а в списке дел потерялся бы хвост.
	ErrCut = errors.New("ответ модели оборвался")
)

// UserMessage — что показать человеку. Текст провайдера наружу не отдаём: в нём бывают
// внутренние подробности, а пользователю он всё равно не поможет.
func UserMessage(err error) string {
	switch {
	case errors.Is(err, ErrNotConfigured), errors.Is(err, ErrRejected):
		return "ИИ сейчас не настроен на сервере. Дело можно добавить и без него — укажите день и время."
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, ErrBusy):
		return "ИИ не ответил вовремя. Попробуйте ещё раз через минуту."
	case errors.Is(err, ErrCut):
		return "Слишком много дел в одном сообщении. Разбейте его на две части."
	default:
		return "ИИ ответил непонятно. Попробуйте переформулировать или добавить дело с точным временем."
	}
}

// WholeSentences убирает хвост оборванного текста после последнего законченного предложения.
func WholeSentences(s string) string {
	if i := strings.LastIndexAny(s, ".!?…"); i > 0 {
		_, size := utf8.DecodeRuneInString(s[i:])
		return strings.TrimSpace(s[:i+size])
	}
	return ""
}

// Request — один вопрос модели.
type Request struct {
	Model       string
	System      string
	User        string
	MaxTokens   int
	Temperature float64
	Attempts    int // сколько раз пробовать при временных сбоях; 0 — один раз
}

// Client ходит к провайдеру. Один на процесс: общий пул соединений экономит TLS-рукопожатие на каждом вызове.
type Client struct {
	key     string
	referer string
	base    string
	http    *http.Client
}

// Options — куда и как ходить.
type Options struct {
	Key     string
	BaseURL string // пусто — OpenRouter
	Referer string
	Proxy   string // http/https/socks5; пусто — HTTP(S)_PROXY из окружения
}

// New создаёт клиента.
func New(o Options) *Client {
	t := http.DefaultTransport.(*http.Transport).Clone()
	if p := strings.TrimSpace(o.Proxy); p != "" {
		if u, err := url.Parse(p); err != nil {
			log.Printf("llm: неверный OPENROUTER_PROXY, идём напрямую: %v", err)
		} else {
			t.Proxy = http.ProxyURL(u)
		}
	}
	base := strings.TrimSuffix(strings.TrimSpace(o.BaseURL), "/")
	if base == "" {
		base = defaultBase
	}
	return &Client{
		key:     strings.TrimSpace(o.Key),
		referer: strings.TrimSpace(o.Referer),
		base:    base,
		http:    &http.Client{Transport: t, Timeout: callTimeout},
	}
}

// Configured — можно ли звать модель. Своему серверу ключ обычно не нужен.
func (c *Client) Configured() bool { return c.key != "" || c.base != defaultBase }

// Chat задаёт вопрос и возвращает текст ответа.
func (c *Client) Chat(ctx context.Context, r Request) (string, error) {
	if !c.Configured() {
		return "", ErrNotConfigured
	}
	for attempt := 1; ; attempt++ {
		out, err := c.once(ctx, r)
		if err == nil || !errors.Is(err, ErrBusy) || attempt >= r.Attempts || ctx.Err() != nil {
			return out, err
		}
		log.Printf("llm: повтор %d/%d: %v", attempt, r.Attempts, err)
		t := time.NewTimer(time.Duration(300+300*attempt) * time.Millisecond)
		select {
		case <-ctx.Done():
			t.Stop()
			return "", ctx.Err()
		case <-t.C:
		}
	}
}

func (c *Client) once(ctx context.Context, r Request) (string, error) {
	raw, err := json.Marshal(map[string]any{
		"model":       r.Model,
		"temperature": r.Temperature,
		"max_tokens":  r.MaxTokens,
		// «Размышления» отключены: у reasoning-моделей они добавляют сотни скрытых токенов
		// и 15–60 с задержки к простому JSON-ответу.
		"reasoning": map[string]any{"enabled": false},
		"messages": []map[string]string{
			{"role": "system", "content": r.System},
			{"role": "user", "content": r.User},
		},
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	if c.referer != "" {
		req.Header.Set("HTTP-Referer", c.referer)
	}
	req.Header.Set("X-Title", "PocketSecret")

	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("%w: %v", ErrBusy, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrBusy, err)
	}
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(string(body))
		if len(msg) > 220 {
			msg = msg[:220]
		}
		kind := ErrRejected
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			kind = ErrBusy
		}
		return "", fmt.Errorf("%w: %d %s", kind, resp.StatusCode, msg)
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("%w: %v", ErrBusy, err)
	}
	if len(out.Choices) == 0 || strings.TrimSpace(out.Choices[0].Message.Content) == "" {
		return "", ErrEmpty
	}
	if out.Choices[0].FinishReason == "length" {
		return out.Choices[0].Message.Content, ErrCut
	}
	return out.Choices[0].Message.Content, nil
}
