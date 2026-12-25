package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"pocketsecret/quickadd"
	"strconv"
	"sync"
	"testing"
	"time"

	"pocketsecret/assistant"
	"pocketsecret/middleware"
	"pocketsecret/repository"
)

// memoryJobs — хранилище задач в памяти вместо таблицы smart_task_jobs.
type memoryJobs struct {
	mu   sync.Mutex
	next int
	jobs map[string]repository.SmartTaskJob
}

func (m *memoryJobs) edit(id string, change func(*repository.SmartTaskJob)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	j := m.jobs[id]
	change(&j)
	m.jobs[id] = j
	return nil
}

func (m *memoryJobs) Start(_ context.Context, userID int64) (string, error) {
	m.next++
	id := strconv.Itoa(m.next)
	return id, m.edit(id, func(j *repository.SmartTaskJob) { j.ID, j.UserID, j.Status = id, userID, "pending" })
}

func (m *memoryJobs) MarkRunning(_ context.Context, id string) error {
	return m.edit(id, func(j *repository.SmartTaskJob) { j.Status = "running" })
}

func (m *memoryJobs) Finish(_ context.Context, id string, result map[string]interface{}) error {
	return m.edit(id, func(j *repository.SmartTaskJob) { j.Status, j.Result = "done", result })
}

func (m *memoryJobs) Fail(_ context.Context, id string, status int, body map[string]interface{}) error {
	return m.edit(id, func(j *repository.SmartTaskJob) { j.Status, j.ErrHTTP, j.ErrBody = "failed", status, body })
}

func (m *memoryJobs) GetForUser(_ context.Context, id string, userID int64) (*repository.SmartTaskJob, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok || j.UserID != userID {
		return nil, nil
	}
	return &j, nil
}

func jobStatus(t *testing.T, h *TasksHandler, userID int64, query string) (int, map[string]interface{}) {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "/api/calendar/smart-task?"+query, nil)
	r = r.WithContext(context.WithValue(r.Context(), middleware.UserIDContextKey, userID))
	w := httptest.NewRecorder()
	h.JobStatus(w, r)
	var body map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return w.Code, body
}

// Клиент держит одно соединение и узнаёт о каждом этапе сразу, без опроса раз в полсекунды.
func TestJobStatusWaitsForNews(t *testing.T) {
	h := &TasksHandler{jobs: newJobRunner(&memoryJobs{jobs: map[string]repository.SmartTaskJob{}})}
	id, _ := h.jobs.store.Start(context.Background(), 1)
	think, finish := make(chan struct{}), make(chan struct{})
	if err := h.jobs.reserve(1); err != nil {
		t.Fatal(err)
	}
	h.jobs.run(id, 1, func(_ context.Context, progress func(assistant.Stage)) (map[string]interface{}, error) {
		<-think
		progress(assistant.StageThinking)
		<-finish
		return map[string]interface{}{"tasks": []string{"дело"}}, nil
	})

	go func() { time.Sleep(20 * time.Millisecond); close(think) }()
	started := time.Now()
	if _, body := jobStatus(t, h, 1, "job="+id+"&wait=5"); body["stage"] != "thinking" {
		t.Fatalf("ждали новый этап, получили %v", body)
	}
	go func() { time.Sleep(20 * time.Millisecond); close(finish) }()
	if _, body := jobStatus(t, h, 1, "job="+id+"&wait=5&stage=thinking"); body["status"] != "done" || body["tasks"] == nil {
		t.Fatalf("ждали результат, получили %v", body)
	}
	if took := time.Since(started); took > time.Second {
		t.Errorf("новости должны приходить сразу, а не по таймеру: %v", took)
	}
	if code, _ := jobStatus(t, h, 2, "job="+id); code != http.StatusNotFound {
		t.Errorf("чужая задача не должна быть видна: %d", code)
	}
}

func TestJobFailureReachesClient(t *testing.T) {
	h := &TasksHandler{jobs: newJobRunner(&memoryJobs{jobs: map[string]repository.SmartTaskJob{}})}
	id, _ := h.jobs.store.Start(context.Background(), 1)
	if err := h.jobs.reserve(1); err != nil {
		t.Fatal(err)
	}
	h.jobs.run(id, 1, func(context.Context, func(assistant.Stage)) (map[string]interface{}, error) { panic("ой") })
	if _, body := jobStatus(t, h, 1, "job="+id+"&wait=5"); body["status"] != "error" || body["detail"] == "" {
		t.Errorf("паника в фоне должна стать понятной ошибкой: %v", body)
	}
}

// Лимит дел списывается после ответа модели, поэтому залп запросов одного человека надо сдержать отдельно.
func TestJobsPerUserAreLimited(t *testing.T) {
	r := newJobRunner(nil)
	if r.reserve(1) != nil || r.reserve(1) != nil || r.reserve(1) == nil {
		t.Error("одному человеку — не больше двух задач сразу")
	}
	if r.reserve(2) != nil {
		t.Error("чужие задачи не должны мешать")
	}
	r.release(1)
	if r.reserve(1) != nil {
		t.Error("после завершения место освобождается")
	}
}

// Остановка дожидается начатых задач и не берёт новых.
func TestDrain(t *testing.T) {
	r := newJobRunner(&memoryJobs{jobs: map[string]repository.SmartTaskJob{}})
	id, _ := r.store.Start(context.Background(), 1)
	if err := r.reserve(1); err != nil {
		t.Fatal(err)
	}
	finish := make(chan struct{})
	r.run(id, 1, func(context.Context, func(assistant.Stage)) (map[string]interface{}, error) {
		<-finish
		return nil, nil
	})

	drained := make(chan struct{})
	go func() { r.drain(context.Background()); close(drained) }()
	for i := 0; r.reserve(2) == nil; i++ { // drain только что запущен: ждём, пока он закроет приём
		r.release(2)
		if i > 1000 {
			t.Fatal("во время остановки берутся новые задачи")
		}
		time.Sleep(time.Millisecond)
	}
	select {
	case <-drained:
		t.Fatal("остановка не дождалась начатой задачи")
	case <-time.After(20 * time.Millisecond):
	}
	close(finish)
	select {
	case <-drained:
	case <-time.After(2 * time.Second):
		t.Fatal("остановка не завершилась после последней задачи")
	}
}

// Итог задачи не записался в базу: клиент должен получить ответ, а не вечное «выполняется».
func TestLostJobIsReported(t *testing.T) {
	h := &TasksHandler{jobs: newJobRunner(&memoryJobs{jobs: map[string]repository.SmartTaskJob{}})}
	id, _ := h.jobs.store.Start(context.Background(), 1)
	if _, body := jobStatus(t, h, 1, "job="+id+"&wait=5"); body["status"] != "error" || body["error"] != "lost" {
		t.Errorf("потерянная задача: %v", body)
	}
}

func TestTaskDTO(t *testing.T) {
	msk := time.FixedZone("MSK", 3*3600)
	e, wrong := entryOf(quickadd.Draft{Title: " Созвон ", Date: "2026-12-26", Time: "15:00", Duration: 30}, msk)
	if wrong != "" || e.Title != "Созвон" || e.Start != 15*60 || e.Date.Format(time.DateOnly) != "2026-12-26" {
		t.Errorf("%+v %q", e, wrong)
	}
	if got := (quickadd.Result{Tasks: []quickadd.Task{e.Task}}).Answer().Tasks[0]; got.Date != "2026-12-26" || got.Time != "15:00" || got.Duration != 30 {
		t.Errorf("туда и обратно: %+v", got)
	}
	for name, bad := range map[string]quickadd.Draft{
		"без названия": {}, "дата": {Title: "x", Date: "26.12"}, "время": {Title: "x", Time: "25:00"},
		"часть дня": {Title: "x", Part: "когда-нибудь"}, "цвет": {Title: "x", ColorID: "99"}, "длительность": {Title: "x", Duration: 9999},
	} {
		if _, wrong := entryOf(bad, msk); wrong == "" {
			t.Errorf("%s: ожидался отказ", name)
		}
	}
}
