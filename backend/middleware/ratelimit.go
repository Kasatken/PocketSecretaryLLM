package middleware

import (
	"sync"
	"time"
)

type bucket struct {
	count   int
	started time.Time
}

// RateLimiter ограничивает число обращений за окно времени. Ключ — что угодно: IP, id пользователя.
type RateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	buckets map[string]bucket
	swept   time.Time
}

// NewRateLimiter разрешает limit обращений за window.
func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{limit: limit, window: window, buckets: make(map[string]bucket), swept: time.Now()}
}

// Allow учитывает обращение и говорит, можно ли его выполнить.
func (l *RateLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	l.sweep(now)
	b := l.buckets[key]
	if b.started.IsZero() || now.Sub(b.started) > l.window {
		l.buckets[key] = bucket{count: 1, started: now}
		return true
	}
	if b.count >= l.limit {
		return false
	}
	b.count++
	l.buckets[key] = b
	return true
}

// sweep раз в окно убирает истёкшие записи: без этого каждый новый IP оставался бы в памяти навсегда.
func (l *RateLimiter) sweep(now time.Time) {
	if now.Sub(l.swept) < l.window {
		return
	}
	l.swept = now
	for key, b := range l.buckets {
		if now.Sub(b.started) > l.window {
			delete(l.buckets, key)
		}
	}
}
