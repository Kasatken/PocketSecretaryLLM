package middleware

import (
	"testing"
	"time"
)

func TestRateLimiter(t *testing.T) {
	l := NewRateLimiter(2, 20*time.Millisecond)
	if !l.Allow("a") || !l.Allow("a") || l.Allow("a") {
		t.Fatal("третье обращение подряд должно быть отклонено")
	}
	if !l.Allow("b") {
		t.Fatal("чужой лимит не должен мешать")
	}
	time.Sleep(25 * time.Millisecond)
	if !l.Allow("a") {
		t.Fatal("в новом окне счёт начинается заново")
	}
	if len(l.buckets) != 1 {
		t.Errorf("истёкшие записи должны убираться, осталось %d", len(l.buckets))
	}
}
