// Сервер «Карманного секретаря»: HTTP API, фоновые задачи ИИ и Telegram-бот в одном процессе.
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata" // таймзоны внутри бинарника: на минимальном сервере их может не быть

	_ "github.com/lib/pq"

	"pocketsecret/assistant"
	"pocketsecret/config"
	"pocketsecret/handlers"
	"pocketsecret/llm"
	"pocketsecret/middleware"
	"pocketsecret/migrations"
	"pocketsecret/repository"
	"pocketsecret/security"
)

func main() {
	cfg := config.Load()
	if err := cfg.Validate(); err != nil {
		log.Fatalf("FATAL: %v", err)
	}
	if len(cfg.TokenEncryptionKey) == 0 {
		log.Printf("WARNING: TOKEN_ENCRYPTION_KEY не задан — токены Google хранятся открыто. Годится только для локального запуска")
	}
	db := openDB(cfg.DatabaseURL, cfg.DBMaxConns)
	defer db.Close()
	if err := migrations.Run(context.Background(), db); err != nil {
		log.Fatalf("run migrations: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(cfg.UploadDir, "avatars"), 0o755); err != nil {
		log.Fatalf("upload dir: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	mux := http.NewServeMux()
	tasks := wire(ctx, mux, cfg, db)

	srv := &http.Server{
		Addr:              "127.0.0.1:" + cfg.Port,
		Handler:           middleware.Observe(middleware.CORS(cfg.AllowedOrigin, mux)),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	go func() {
		log.Printf("listening on %s", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	// Плавная остановка. Сначала дожидаемся задач ИИ, продолжая отвечать на остальные запросы, и только потом
	// закрываем порт: при деплое сайт недоступен секунду, а не всё время, пока модель думает.
	<-ctx.Done()
	stop() // второй сигнал остановит сразу
	log.Printf("shutting down…")
	shutdown, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	tasks.Drain(shutdown)
	if err := srv.Shutdown(shutdown); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

// wire собирает зависимости и подключает маршруты.
func wire(ctx context.Context, mux *http.ServeMux, cfg config.Config, db *sql.DB) *handlers.TasksHandler {
	users := repository.NewUserRepository(db)
	links := repository.NewGoogleCalendarRepository(db, cfg.TokenEncryptionKey)
	quota := repository.NewSmartTaskRepository(db)
	jobs := repository.NewSmartTaskJobRepository(db)
	completions := repository.NewCalendarCompletionRepository(db)
	focus := repository.NewFocusRepository(db)

	tokens := security.NewTokenManager(cfg.JWTAccessSecret, cfg.JWTRefreshSecret, cfg.AccessTTL, cfg.RefreshTTL)
	calendar := handlers.NewCalendarAccess(cfg, links)
	model := llm.New(llm.Options{Key: cfg.OpenRouterAPIKey, BaseURL: cfg.LLMBaseURL, Referer: cfg.OpenRouterReferer, Proxy: cfg.OpenRouterProxy})
	service := assistant.New(calendar, model, quota, cfg.OpenRouterModel, cfg.SmartTaskMaxTokens)

	google := handlers.NewGoogleOAuthHandler(cfg, links, users, tokens)
	auth := handlers.NewAuthHandler(users, tokens, cfg, quota, completions, google)
	events := handlers.NewCalendarEventsHandler(calendar, users, completions)
	tasks := handlers.NewTasksHandler(cfg, calendar, users, service, jobs)
	backlog := handlers.NewBacklogIdeasHandler(tasks, repository.NewBacklogIdeaRepository(db))
	spaces := handlers.NewCollabHandler(calendar, users, repository.NewCollabRepository(db))
	advice := handlers.NewDailyAdviceHandler(cfg, calendar, model, users, repository.NewDailyAdviceRepository(db))
	report := handlers.NewWeeklyReportHandler(cfg, users, calendar, model, completions, repository.NewWeeklyReportRepository(db))

	protect := func(h http.HandlerFunc) http.Handler { return middleware.RequireAuth(tokens, h) }

	mux.HandleFunc("/api/health", handlers.Health)
	mux.HandleFunc("POST /api/try", tasks.Try)
	mux.Handle("GET /api/static/avatars/", avatars(cfg.UploadDir))

	mux.HandleFunc("POST /api/auth/register", auth.Register)
	mux.HandleFunc("POST /api/auth/login", auth.Login)
	mux.HandleFunc("POST /api/auth/refresh", auth.Refresh)
	mux.HandleFunc("POST /api/auth/logout", auth.Logout)
	mux.Handle("/api/auth/me", protect(auth.Me))
	mux.Handle("POST /api/auth/me/avatar", protect(auth.UploadAvatar))
	mux.Handle("POST /api/auth/me/promo", protect(auth.RedeemPromo))
	mux.Handle("GET /api/auth/me/xp-rank", protect(auth.MeXpRank))
	mux.Handle("GET /api/auth/me/stats", protect(auth.MeStats))
	mux.HandleFunc("GET /api/auth/google/start", google.Start)
	mux.HandleFunc("GET /api/auth/google/login", google.StartLogin)
	mux.HandleFunc("GET /api/auth/google/callback", google.Callback)
	mux.Handle("GET /api/auth/google/status", protect(google.Status))

	mux.Handle("GET /api/calendar/events", protect(events.ListEvents))
	mux.Handle("POST /api/calendar/events", protect(tasks.Create))
	mux.Handle("PATCH /api/calendar/events/{id}", protect(events.UpdateEvent))
	mux.Handle("DELETE /api/calendar/events/{id}", protect(events.DeleteEvent))
	mux.Handle("POST /api/calendar/events/{id}/complete", protect(events.CompleteEvent))
	mux.Handle("DELETE /api/calendar/events/{id}/complete", protect(events.UncompleteEvent))
	mux.Handle("POST /api/calendar/parse", protect(tasks.Parse))
	mux.Handle("POST /api/calendar/smart-task", protect(tasks.Smart))
	mux.Handle("GET /api/calendar/smart-task", protect(tasks.JobStatus))
	mux.Handle("GET /api/calendar/daily-advice", protect(advice.ServeHTTP))
	mux.Handle("GET /api/reports/weekly", protect(report.ServeHTTP))

	mux.Handle("GET /api/backlog/ideas", protect(backlog.ListIdeas))
	mux.Handle("POST /api/backlog/ideas", protect(backlog.CreateIdea))
	mux.Handle("DELETE /api/backlog/ideas/{id}", protect(backlog.DeleteIdea))
	mux.Handle("POST /api/backlog/ideas/{id}/schedule", protect(backlog.ScheduleIdea))
	spaces.Routes(mux, protect)

	// Задачи, начатые прошлым процессом, уже никто не закончит: сразу отдаём клиентам ошибку, а не вечное ожидание.
	if n, err := jobs.FailOrphaned(ctx); err != nil {
		log.Printf("ai jobs: fail orphaned: %v", err)
	} else if n > 0 {
		log.Printf("ai jobs: помечено failed после рестарта: %d", n)
	}
	every(ctx, 5*time.Minute, "ai jobs cleanup", jobs.DeleteExpired)

	// Бот поднимается только при полном комплекте настроек: без секрета вебхук принимал бы
	// апдейты от кого угодно, без имени бота не собрать диплинк для кнопки «Я тоже».
	if cfg.TelegramBotToken == "" || cfg.TelegramWebhookSecret == "" || cfg.TelegramBotUsername == "" {
		log.Printf("telegram bot: выключен (нужны TELEGRAM_BOT_TOKEN, TELEGRAM_BOT_USERNAME, TELEGRAM_WEBHOOK_SECRET)")
		return tasks
	}
	telegram := handlers.NewTelegramHandler(cfg, users, focus)
	mux.Handle("POST /api/tg/webhook", telegram)
	// Расписание сессий живёт в БД, поэтому перезапуск процесса не теряет ни одной назначенной.
	every(ctx, 30*time.Second, "focus tick", func(ctx context.Context) (int64, error) {
		telegram.Tick(ctx)
		return 0, nil
	})
	every(ctx, 6*time.Hour, "focus drafts cleanup", focus.DeleteStaleDrafts)
	log.Printf("telegram bot: вебхук на /api/tg/webhook, бот @%s", cfg.TelegramBotUsername)
	return tasks
}

// every запускает job по таймеру до остановки сервера. job возвращает, сколько записей обработал.
func every(ctx context.Context, period time.Duration, name string, job func(context.Context) (int64, error)) {
	go func() {
		ticker := time.NewTicker(period)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			run, cancel := context.WithTimeout(ctx, min(period, 30*time.Second))
			n, err := job(run)
			cancel()
			if err != nil {
				log.Printf("%s: %v", name, err)
			} else if n > 0 {
				log.Printf("%s: %d", name, n)
			}
		}
	}()
}

// avatars раздаёт фото по точному имени. Список каталога закрыт: иначе любой мог бы скачать фото всех пользователей.
// Имя файла меняется при каждой загрузке, поэтому браузер может хранить его сколько угодно.
func avatars(uploadDir string) http.Handler {
	files := http.StripPrefix("/api/static/avatars/", http.FileServer(http.Dir(filepath.Join(uploadDir, "avatars"))))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		files.ServeHTTP(w, r)
	})
}

func openDB(dsn string, maxConns int) *sql.DB {
	if dsn == "" {
		log.Fatal("DATABASE_URL is required")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	db.SetConnMaxLifetime(5 * time.Minute)
	db.SetMaxOpenConns(maxConns)
	db.SetMaxIdleConns(max(maxConns/2, 1))
	if err := db.Ping(); err != nil {
		log.Fatalf("ping db: %v", err)
	}
	return db
}
