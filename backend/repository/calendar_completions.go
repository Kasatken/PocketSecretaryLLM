package repository

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/lib/pq"

	"pocketsecret/config"
)

type CompletionStats struct {
	CompletedWeek  int
	TotalCompleted int
	Streak         int
}

type CalendarCompletionRepository struct {
	db *sql.DB
}

func NewCalendarCompletionRepository(db *sql.DB) *CalendarCompletionRepository {
	return &CalendarCompletionRepository{db: db}
}

// SetCompleted ставит или снимает отметку и в той же транзакции начисляет или возвращает опыт.
// changed == false — отметка уже была в нужном состоянии, опыт не изменился.
func (r *CalendarCompletionRepository) SetCompleted(ctx context.Context, userID int64, googleEventID string, done bool, xp int64) (changed bool, err error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	query := `INSERT INTO calendar_event_completions (user_id, google_event_id) VALUES ($1, $2)
		ON CONFLICT (user_id, google_event_id) DO NOTHING`
	if !done {
		query, xp = `DELETE FROM calendar_event_completions WHERE user_id = $1 AND google_event_id = $2`, -xp
	}
	res, err := tx.ExecContext(ctx, query, userID, googleEventID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil || n == 0 {
		return false, err
	}
	// Уровень — это опыт/100 + 1; ниже нуля опыт не опускается.
	if _, err := tx.ExecContext(ctx, `
		UPDATE users SET
			experience_points = GREATEST(experience_points + $2, 0),
			level = GREATEST(experience_points + $2, 0) / 100 + 1,
			updated_at = NOW()
		WHERE id = $1
	`, userID, xp); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// CompletedEventIDs returns the subset of googleEventIDs that are marked completed for this user.
func (r *CalendarCompletionRepository) CompletedEventIDs(ctx context.Context, userID int64, googleEventIDs []string) (map[string]bool, error) {
	out := make(map[string]bool)
	if len(googleEventIDs) == 0 {
		return out, nil
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT google_event_id
		FROM calendar_event_completions
		WHERE user_id = $1 AND google_event_id = ANY($2::text[])
	`, userID, pq.Array(googleEventIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// GetStats returns completion stats for the user. tz — IANA-таймзона пользователя
// (границы дня для стрика); пустая или неизвестная — таймзона приложения.
func (r *CalendarCompletionRepository) GetStats(ctx context.Context, userID int64, tz string) (CompletionStats, error) {
	tzName := strings.TrimSpace(tz)
	loc := config.AppLocation()
	if tzName != "" {
		if l, err := time.LoadLocation(tzName); err == nil {
			loc = l
		} else {
			tzName = config.AppTimeZone
		}
	} else {
		tzName = config.AppTimeZone
	}

	var total, week int
	if err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM calendar_event_completions WHERE user_id = $1`,
		userID,
	).Scan(&total); err != nil {
		return CompletionStats{}, err
	}
	if err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM calendar_event_completions WHERE user_id = $1 AND completed_at >= NOW() - INTERVAL '7 days'`,
		userID,
	).Scan(&week); err != nil {
		return CompletionStats{}, err
	}

	rows, err := r.db.QueryContext(ctx,
		`SELECT DISTINCT DATE(completed_at AT TIME ZONE $2::text)
		 FROM calendar_event_completions
		 WHERE user_id = $1 AND completed_at >= NOW() - INTERVAL '365 days'
		 ORDER BY 1 DESC`,
		userID, tzName,
	)
	if err != nil {
		return CompletionStats{}, err
	}
	defer rows.Close()

	var days []time.Time
	for rows.Next() {
		var d time.Time
		if err := rows.Scan(&d); err != nil {
			return CompletionStats{}, err
		}
		days = append(days, d)
	}
	if err := rows.Err(); err != nil {
		return CompletionStats{}, err
	}

	return CompletionStats{
		CompletedWeek:  week,
		TotalCompleted: total,
		Streak:         calcCompletionStreak(days, loc),
	}, nil
}

func calcCompletionStreak(days []time.Time, loc *time.Location) int {
	if len(days) == 0 {
		return 0
	}
	now := time.Now().In(loc)
	todayUTC := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	yesterdayUTC := todayUTC.AddDate(0, 0, -1)

	// most recent day with completions
	first := days[0].UTC().Truncate(24 * time.Hour)
	cursor := todayUTC
	if !first.Equal(todayUTC) {
		if !first.Equal(yesterdayUTC) {
			return 0
		}
		cursor = yesterdayUTC
	}

	streak := 0
	for _, d := range days {
		day := d.UTC().Truncate(24 * time.Hour)
		if day.Equal(cursor) {
			streak++
			cursor = cursor.AddDate(0, 0, -1)
		} else if day.Before(cursor) {
			break
		}
	}
	return streak
}
