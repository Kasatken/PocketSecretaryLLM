package middleware

import (
	"log"
	"net/http"
	"strings"
	"time"
)

// slowRequest — запросы дольше этого попадают в журнал, даже если закончились успешно.
const slowRequest = 1500 * time.Millisecond

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Unwrap нужен http.ResponseController, чтобы добраться до исходного писателя.
func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// Observe пишет в журнал медленные и сломавшиеся запросы. Параметры и идентификаторы из адреса
// не пишутся: среди них бывают секретные ссылки-приглашения.
func Observe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		started := time.Now()
		next.ServeHTTP(rec, r)
		took := time.Since(started)
		waiting := r.URL.Query().Has("wait") // клиент сам попросил подержать соединение
		if rec.status >= 500 || (took > slowRequest && !waiting) {
			log.Printf("http %d %s %s %dms", rec.status, r.Method, routeLabel(r.URL.Path), took.Milliseconds())
		}
	})
}

// routeLabel заменяет идентификаторы в пути: /api/spaces/42/proposals → /api/spaces/:id/proposals.
func routeLabel(path string) string {
	parts := strings.Split(path, "/")
	for i, p := range parts {
		if len(p) > 20 || (p != "" && p[0] >= '0' && p[0] <= '9') {
			parts[i] = ":id"
		}
	}
	return strings.Join(parts, "/")
}
