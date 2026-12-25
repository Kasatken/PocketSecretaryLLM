package handlers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"pocketsecret/assistant"
	"pocketsecret/config"
	"pocketsecret/gcal"
	"pocketsecret/llm"
	"pocketsecret/models"
	"pocketsecret/repository"
)

const dailyAdviceHorizonDays = 6

// adviceMinAge — не пересоздаём совет чаще: иначе каждое добавленное дело стоило бы отдельного запроса к ИИ.
const adviceMinAge = 45 * time.Minute

const dailyAdviceSystem = `Ты — лаконичный и внимательный коуч по продуктивности для русскообразного пользователя приложения-календаря.

Задача: проанализировать расписание из Google Календаря (сегодня и ближайшие дни) и дать ОДИН полезный совет на текущий день — как лучше распределить энергию и время.

Правила ответа:
- Пиши только обычный текст на русском. Никакого Markdown, эмодзи, списков (через «-», «*» или цифры), JSON или выделения жирным.
- Строго 2–4 коротких предложения, общий объём до ~700 символов. Без воды: не пересказывай расписание целиком и не начинай с очевидностей; каждое предложение — новая мысль или действие.
- Завершай ответ последним цельным предложением с точкой в конце; не обрывай на середине слова, времени или скобки.
- Фокус — на сегодняшнем дне. Упоминай конкретику из календаря (например: «между созвоном X и встречей Y»), но не выдумывай события, которых нет во входных данных.
- Про завтра и дальше — не больше одного короткого предложения и только если это реально меняет план на сегодня (подготовка, сон, перенос нагрузки); иначе не отвлекай на будущие дни.
- Совет должен быть прикладным: конкретное действие (глубокая работа в окне, пауза после блока, лёгкая подготовка к важному пункту завтра сегодня вечером).
- Оценивай энергию: разгрузка при плотных блоках, «дыры» для фокуса или отдыха.
- Не давай медицинских, юридических или финансовых инструкций; избегай категоричных обещаний и слов «всегда», «никогда», «обязательно».
- Если календарь пуст — мягко предложи структурировать день (фокус, перерывы, глубокая работа) без давления и наставлений.`

// adviceRefreshBucket хранит временны́е метки запросов за скользящее окно 1 час.
type adviceRefreshBucket struct {
	timestamps []time.Time
}

// DailyAdviceHandler — GET /api/calendar/daily-advice
type DailyAdviceHandler struct {
	cfg    config.Config
	access *CalendarAccess
	model  *llm.Client
	users  *repository.UserRepository
	cache  *repository.DailyAdviceRepository

	refreshMu  sync.Mutex
	refreshMap map[int64]adviceRefreshBucket
}

func NewDailyAdviceHandler(cfg config.Config, access *CalendarAccess, model *llm.Client, users *repository.UserRepository, cache *repository.DailyAdviceRepository) *DailyAdviceHandler {
	h := &DailyAdviceHandler{
		cfg:        cfg,
		access:     access,
		model:      model,
		users:      users,
		cache:      cache,
		refreshMap: make(map[int64]adviceRefreshBucket),
	}
	go h.cleanRefreshMap()
	return h
}

// cleanRefreshMap раз в час удаляет записи, у которых не осталось актуальных меток в окне.
func (h *DailyAdviceHandler) cleanRefreshMap() {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for range ticker.C {
		cutoff := time.Now().Add(-time.Hour)
		h.refreshMu.Lock()
		for id, b := range h.refreshMap {
			n := 0
			for _, t := range b.timestamps {
				if t.After(cutoff) {
					b.timestamps[n] = t
					n++
				}
			}
			if n == 0 {
				delete(h.refreshMap, id)
			} else {
				h.refreshMap[id] = adviceRefreshBucket{timestamps: b.timestamps[:n]}
			}
		}
		h.refreshMu.Unlock()
	}
}

// allowRefresh проверяет hourly-лимит принудительных обновлений через истинное скользящее окно.
// Возвращает false и текущий счётчик, если лимит превышен.
func (h *DailyAdviceHandler) allowRefresh(userID int64, hourLimit int) (ok bool, used int) {
	h.refreshMu.Lock()
	defer h.refreshMu.Unlock()
	now := time.Now()
	cutoff := now.Add(-time.Hour)

	b := h.refreshMap[userID]
	// Выбрасываем метки старше часа (скользящее окно).
	n := 0
	for _, t := range b.timestamps {
		if t.After(cutoff) {
			b.timestamps[n] = t
			n++
		}
	}
	b.timestamps = b.timestamps[:n]

	if len(b.timestamps) >= hourLimit {
		h.refreshMap[userID] = b
		return false, len(b.timestamps)
	}
	b.timestamps = append(b.timestamps, now)
	h.refreshMap[userID] = b
	return true, len(b.timestamps)
}

// ServeHTTP handles GET /api/calendar/daily-advice?refresh=1
func (h *DailyAdviceHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	userID, ok := currentUser(w, r)
	if !ok {
		return
	}

	// Пользователь нужен трижды (лимит refresh, таймзона, персонализация) — грузим один раз.
	var adviceUser *models.User
	if h.users != nil {
		if u, e := h.users.FindByID(r.Context(), userID); e == nil {
			adviceUser = u
		} else {
			log.Printf("daily-advice user load: %v", e)
		}
	}

	refresh := r.URL.Query().Get("refresh") == "1" || strings.EqualFold(r.URL.Query().Get("refresh"), "true")

	if refresh {
		plan := ""
		if adviceUser != nil {
			plan = adviceUser.Plan
		}
		hourLimit := h.cfg.FreeAdviceRefreshPerHour
		if hourLimit <= 0 {
			hourLimit = 5
		}
		if isProPlan(plan) {
			hourLimit = h.cfg.ProAdviceRefreshPerHour
			if hourLimit <= 0 {
				hourLimit = 20
			}
		}
		if ok, used := h.allowRefresh(userID, hourLimit); !ok {
			writeJSON(w, http.StatusTooManyRequests, map[string]interface{}{
				"detail":     fmt.Sprintf("Слишком много обновлений: %d/%d в час. Подождите до следующего часа.", used, hourLimit),
				"used":       used,
				"hour_limit": hourLimit,
			})
			return
		}
	}

	loc, tzName := userLocation(adviceUser)
	now := time.Now().In(loc)
	dayStr := now.Format("2006-01-02")

	// Должно быть ≥ таймаута HTTP-клиента OpenRouter (90 с), иначе контекст рвёт ответ раньше и получается 502.
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()

	acc, err := h.access.account(ctx, userID)
	switch err {
	case nil:
	case errGoogleOff, errGoogleNotLinked:
		writeJSON(w, http.StatusOK, map[string]interface{}{"linked": false, "advice": nil})
		return
	default:
		fail(w, "daily-advice account", err)
		return
	}

	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	events, err := h.access.List(ctx, acc, start, start.AddDate(0, 0, dailyAdviceHorizonDays+1))
	if err != nil {
		problem := assistant.CalendarProblem(err)
		if problem.Code == "google_access" {
			writeJSON(w, http.StatusOK, map[string]interface{}{"linked": false, "access_lost": true, "advice": nil})
			return
		}
		fail(w, "daily-advice events", problem)
		return
	}
	// Сигнатура по всем событиям окна: новое или изменённое дело в любой из дней (в т.ч. только сегодня) инвалидирует кэш.
	sig := eventsSignature(events)
	scheduleText := formatScheduleForAdvice(events, loc)
	displayName := "пользователь"
	var coachCtx strings.Builder
	if u := adviceUser; u != nil {
		personaHash := sha256.Sum256([]byte(
			strings.TrimSpace(u.Bio) + "\n" +
				strings.TrimSpace(u.PersonalizationNote) + "\n" +
				strings.TrimSpace(u.Chronotype),
		))
		sig += "|p:" + hex.EncodeToString(personaHash[:8])
		if n := strings.TrimSpace(u.DisplayName); n != "" {
			displayName = n
		}
		if b := strings.TrimSpace(u.Bio); b != "" {
			coachCtx.WriteString("\nПрофиль (раздел «о себе»): ")
			coachCtx.WriteString(b)
		}
		if p := strings.TrimSpace(u.PersonalizationNote); p != "" {
			coachCtx.WriteString("\nКраткая персонализация: ")
			coachCtx.WriteString(p)
		}
		if c := strings.TrimSpace(u.Chronotype); c != "" {
			if line := assistant.Chronotype(c); line != "" {
				coachCtx.WriteString("\nБиоритмы: ")
				coachCtx.WriteString(line)
			}
		}
	}

	cached, err := h.cache.Get(ctx, userID, dayStr)
	if err != nil {
		log.Printf("daily-advice cache read: %v", err)
	}
	if cached != nil && !refresh && (cached.EventsSig == sig || time.Since(cached.UpdatedAt) < adviceMinAge) {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"linked": true, "advice": strings.TrimSpace(cached.Text), "cached": true, "events_count": len(events),
		})
		return
	}

	model := strings.TrimSpace(h.cfg.OpenRouterModelAdvice)
	if model == "" {
		model = strings.TrimSpace(h.cfg.OpenRouterModel)
	}
	maxTok := h.cfg.AdviceMaxTokens
	if maxTok <= 0 {
		maxTok = 700
	}

	userMsg := fmt.Sprintf(
		"Часовой пояс для интерпретации дат: %s\nТекущие дата и время: %s (%s)\nИмя (для обращения): %s%s\n\nСобытия календаря на сегодня и ближайшие %d дней:\n%s",
		tzName,
		now.Format("2006-01-02 15:04"),
		weekdayRu(now.Weekday()),
		displayName,
		coachCtx.String(),
		dailyAdviceHorizonDays+1,
		scheduleText,
	)

	content, err := h.model.Chat(ctx, llm.Request{
		Model: model, System: dailyAdviceSystem, User: userMsg, MaxTokens: maxTok, Temperature: 0.45, Attempts: 3,
	})
	if errors.Is(err, llm.ErrCut) {
		content, err = llm.WholeSentences(content), nil
	}
	if err != nil || content == "" {
		log.Printf("daily-advice model: %v", err)
		if cached != nil { // вчерашний ответ ИИ лучше пустого места
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"linked": true, "advice": strings.TrimSpace(cached.Text), "cached": true, "stale": true,
				"events_count": len(events), "retry_suggest": "ИИ сейчас не отвечает — это предыдущий совет.",
			})
			return
		}
		writeError(w, http.StatusBadGateway, "ai_failed", "Совет пока не получился: ИИ не ответил. Обновите чуть позже.")
		return
	}
	advice := clampAdviceText(strings.TrimSpace(content))

	if advice != "" {
		if err := h.cache.Upsert(ctx, userID, dayStr, advice, sig); err != nil {
			log.Printf("daily-advice cache write: %v", err)
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"linked":       true,
		"advice":       advice,
		"cached":       false,
		"events_count": len(events),
	})
}

func eventsSignature(events []gcal.Event) string {
	lines := make([]string, 0, len(events))
	for _, e := range events {
		lines = append(lines, e.ID+"\t"+e.Start.Format(time.RFC3339)+"\t"+e.End.Format(time.RFC3339)+"\t"+e.Title)
	}
	sort.Strings(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}

// formatScheduleForAdvice — расписание по дням для модели.
func formatScheduleForAdvice(events []gcal.Event, loc *time.Location) string {
	if len(events) == 0 {
		return "(В календаре нет событий на эти дни.)\n"
	}
	type line struct{ day, slot, title string }
	lines := make([]line, 0, len(events))
	for _, e := range events {
		if e.AllDay {
			lines = append(lines, line{day: e.Day, title: "весь день — " + e.Title})
			continue
		}
		start, end := e.Start.In(loc), e.End.In(loc)
		lines = append(lines, line{day: start.Format(time.DateOnly), slot: start.Format("15:04"),
			title: start.Format("15:04") + "–" + end.Format("15:04") + " — " + e.Title})
	}
	sort.SliceStable(lines, func(i, j int) bool {
		if lines[i].day != lines[j].day {
			return lines[i].day < lines[j].day
		}
		return lines[i].slot < lines[j].slot
	})
	var b strings.Builder
	day := ""
	for _, ln := range lines {
		if ln.day != day {
			if day != "" {
				b.WriteString("\n")
			}
			day = ln.day
			b.WriteString(day + ":\n")
		}
		b.WriteString("  • " + ln.title + "\n")
	}
	return b.String()
}

func weekdayRu(w time.Weekday) string {
	return [...]string{"воскресенье", "понедельник", "вторник", "среда", "четверг", "пятница", "суббота"}[w]
}

func clampAdviceText(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	const maxRunes = 1400
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes]) + "…"
}
