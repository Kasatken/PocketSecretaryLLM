package handlers

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"pocketsecret/assistant"
	"pocketsecret/models"
	"pocketsecret/repository"
)

const (
	jobsParallel = 8                // сколько запросов к модели идёт одновременно на весь сервер
	jobsPerUser  = 2                // и сколько — у одного человека: лимит дел списывается после ответа модели, залп обошёл бы его
	jobTimeout   = 4 * time.Minute  // чтение календаря, ответ модели и запись событий
	maxWait      = 25 * time.Second // сколько GET держит соединение в ожидании новостей
)

// jobRunner выполняет запросы к модели в фоне. Результат лежит в БД, поэтому переживает обрыв связи
// у клиента; «живые» новости (этапы) — в памяти, чтобы не опрашивать БД каждые полсекунды.
type jobRunner struct {
	store jobStore
	slots chan struct{}
	wg    sync.WaitGroup

	mu      sync.Mutex
	live    map[string]*liveJob
	byUser  map[int64]int
	closing bool // сервер останавливается: новых задач не берём
}

// jobStore — где лежат состояния и результаты задач.
type jobStore interface {
	Start(ctx context.Context, userID int64) (string, error)
	MarkRunning(ctx context.Context, id string) error
	Finish(ctx context.Context, id string, result map[string]interface{}) error
	Fail(ctx context.Context, id string, status int, body map[string]interface{}) error
	GetForUser(ctx context.Context, id string, userID int64) (*repository.SmartTaskJob, error)
}

type liveJob struct {
	stage   assistant.Stage
	changed chan struct{} // закрывается при каждой новости
}

func newJobRunner(store jobStore) *jobRunner {
	return &jobRunner{store: store, slots: make(chan struct{}, jobsParallel), live: map[string]*liveJob{}, byUser: map[int64]int{}}
}

// Почему задачу нельзя начать прямо сейчас.
var (
	errJobsBusy = &assistant.Problem{Status: http.StatusTooManyRequests, Code: "busy",
		Message: "ИИ ещё раскладывает предыдущие дела. Дождитесь ответа."}
	errJobsClosing = &assistant.Problem{Status: http.StatusServiceUnavailable, Code: "restarting",
		Message: "Сервер обновляется. Попробуйте через минуту."}
)

// reserve занимает место под задачу. Счётчик ожидания остановки растёт здесь же, под замком:
// иначе задача могла бы начаться уже после того, как drain решил, что ждать некого.
func (r *jobRunner) reserve(userID int64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case r.closing:
		return errJobsClosing
	case r.byUser[userID] >= jobsPerUser:
		return errJobsBusy
	}
	r.byUser[userID]++
	r.wg.Add(1)
	return nil
}

func (r *jobRunner) release(userID int64) {
	defer r.wg.Done()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.byUser[userID]--; r.byUser[userID] <= 0 {
		delete(r.byUser, userID)
	}
}

func (r *jobRunner) announce(id string, stage assistant.Stage) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if j := r.live[id]; j != nil {
		j.stage = stage
		close(j.changed)
		j.changed = make(chan struct{})
	}
}

func (r *jobRunner) finish(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if j := r.live[id]; j != nil {
		close(j.changed)
		delete(r.live, id)
	}
}

// watch — текущий этап и канал, который закроется при следующей новости.
func (r *jobRunner) watch(id string) (assistant.Stage, <-chan struct{}, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if j := r.live[id]; j != nil {
		return j.stage, j.changed, true
	}
	return "", nil, false
}

// run запускает work в фоне и сохраняет его итог. Место должно быть занято через reserve; run его освободит.
func (r *jobRunner) run(id string, userID int64, work func(ctx context.Context, progress func(assistant.Stage)) (map[string]interface{}, error)) {
	r.mu.Lock()
	r.live[id] = &liveJob{changed: make(chan struct{})}
	r.mu.Unlock()
	go func() {
		defer r.release(userID)
		defer r.finish(id) // после записи в БД: ожидающий клиент должен прочитать уже готовый результат
		defer func() {
			if p := recover(); p != nil {
				log.Printf("ai job: паника: %v", p)
				r.save(func(ctx context.Context) error {
					return r.store.Fail(ctx, id, http.StatusInternalServerError, internalError())
				})
			}
		}()
		r.slots <- struct{}{}
		defer func() { <-r.slots }()

		r.save(func(ctx context.Context) error { return r.store.MarkRunning(ctx, id) })
		ctx, cancel := context.WithTimeout(context.Background(), jobTimeout)
		defer cancel()
		result, err := work(ctx, func(s assistant.Stage) { r.announce(id, s) })
		if err == nil {
			r.save(func(ctx context.Context) error { return r.store.Finish(ctx, id, result) })
			return
		}
		status, body := http.StatusInternalServerError, internalError()
		var p *assistant.Problem
		if errors.As(err, &p) {
			status, body = p.Status, map[string]interface{}{"error": p.Code, "detail": p.Message}
		} else {
			log.Printf("ai job: %v", err)
		}
		r.save(func(ctx context.Context) error { return r.store.Fail(ctx, id, status, body) })
	}()
}

func internalError() map[string]interface{} {
	return map[string]interface{}{"error": "internal", "detail": "На сервере что-то сломалось. Попробуйте ещё раз."}
}

// save пишет в БД со своим коротким сроком: рабочий контекст к этому моменту мог истечь.
// События уже в календаре, поэтому за сообщение об этом стоит побороться.
func (r *jobRunner) save(write func(ctx context.Context) error) {
	for attempt := 1; ; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := write(ctx)
		cancel()
		if err == nil {
			return
		}
		log.Printf("ai job: состояние не сохранено, попытка %d: %v", attempt, err)
		if attempt == 3 {
			return
		}
		time.Sleep(time.Duration(attempt) * 300 * time.Millisecond)
	}
}

func (r *jobRunner) drain(ctx context.Context) {
	r.mu.Lock()
	r.closing = true
	r.mu.Unlock()
	done := make(chan struct{})
	go func() { r.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
		log.Printf("ai job: не дождались завершения начатых задач")
	}
}

// ─── HTTP ──────────────────────────────────────────────────────────────────

func (h *TasksHandler) startJob(w http.ResponseWriter, r *http.Request, p assistant.Person, user *models.User, text string) {
	userID := p.Account.UserID
	// Лимит проверяем до запуска, чтобы ответить сразу; окончательная проверка — атомарная, при списании.
	used, err := h.assistant.UsedToday(r.Context(), userID)
	if err != nil {
		fail(w, "ai quota", err)
		return
	}
	if used >= p.Limit {
		writeJSON(w, http.StatusForbidden, errorBody{Error: "daily_limit", Detail: assistant.LimitMessage(p.Limit), Quota: newQuotaState(used, p.Limit)})
		return
	}
	if !h.aiLimit.Allow(strconv.FormatInt(userID, 10)) {
		writeError(w, http.StatusTooManyRequests, "slow_down", "Слишком много запросов к ИИ за час. Обычные дела можно добавлять без него.")
		return
	}
	if err := h.jobs.reserve(userID); err != nil {
		fail(w, "ai job", err)
		return
	}
	id, err := h.jobs.store.Start(r.Context(), userID)
	if err != nil {
		h.jobs.release(userID)
		fail(w, "ai job start", err)
		return
	}
	h.jobs.run(id, userID, func(ctx context.Context, progress func(assistant.Stage)) (map[string]interface{}, error) {
		out, err := h.assistant.Plan(ctx, p, text, progress)
		if err != nil {
			return nil, err
		}
		return outcomeJSON(out, newQuotaState(out.Used, p.Limit)), nil
	})
	writeJSON(w, http.StatusAccepted, map[string]interface{}{"ok": true, "async": true, "job_id": id})
}

// JobStatus GET /api/calendar/smart-task?job=ID[&wait=20&stage=thinking] — состояние фоновой задачи.
// С wait соединение держится, пока этап не сменится: клиент узнаёт новости сразу и без частых опросов.
func (h *TasksHandler) JobStatus(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	id := strings.TrimSpace(q.Get("job"))
	seconds, _ := strconv.Atoi(q.Get("wait"))
	wait := min(time.Duration(max(seconds, 0))*time.Second, maxWait)
	deadline := time.NewTimer(wait)
	defer deadline.Stop()

	for {
		stage, changed, live := h.jobs.watch(id) // до чтения БД, иначе можно проспать завершение между ними
		job, err := h.jobs.store.GetForUser(r.Context(), id, userID)
		if err != nil {
			fail(w, "ai job status", err)
			return
		}
		if job == nil {
			writeError(w, http.StatusNotFound, "not_found", "Задача не найдена или устарела.")
			return
		}
		finished := job.Status == "done" || job.Status == "failed"
		if !finished && !live {
			// Работать над задачей уже некому, а итога в базе нет: не записался или процесс перезапустили.
			writeJSON(w, http.StatusOK, map[string]interface{}{"ok": false, "status": "error", "http_status": http.StatusInternalServerError,
				"error": "lost", "detail": "Не удалось узнать результат. Загляните в календарь: дела могли уже добавиться."})
			return
		}
		if finished || wait == 0 || string(stage) != q.Get("stage") {
			writeJSON(w, http.StatusOK, jobJSON(job, stage))
			return
		}
		select {
		case <-changed:
		case <-deadline.C:
			writeJSON(w, http.StatusOK, jobJSON(job, stage))
			return
		case <-r.Context().Done():
			return
		}
	}
}

func jobJSON(job *repository.SmartTaskJob, stage assistant.Stage) map[string]interface{} {
	out := map[string]interface{}{"ok": true, "status": job.Status}
	switch job.Status {
	case "done":
		for k, v := range job.Result {
			out[k] = v
		}
	case "failed":
		out["ok"], out["status"], out["http_status"] = false, "error", job.ErrHTTP
		for k, v := range job.ErrBody {
			out[k] = v
		}
	default:
		out["stage"] = stage
	}
	return out
}
