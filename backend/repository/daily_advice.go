package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// CachedAdvice — сохранённый совет дня.
type CachedAdvice struct {
	Text      string
	EventsSig string // отпечаток расписания, для которого совет написан
	UpdatedAt time.Time
}

type DailyAdviceRepository struct {
	db *sql.DB
}

func NewDailyAdviceRepository(db *sql.DB) *DailyAdviceRepository {
	return &DailyAdviceRepository{db: db}
}

// Get возвращает совет за день (YYYY-MM-DD) или nil, если его ещё не было.
func (r *DailyAdviceRepository) Get(ctx context.Context, userID int64, day string) (*CachedAdvice, error) {
	var a CachedAdvice
	err := r.db.QueryRowContext(ctx, `
		SELECT advice, events_sig, updated_at FROM user_daily_advice
		WHERE user_id = $1 AND day = $2::date
	`, userID, day).Scan(&a.Text, &a.EventsSig, &a.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *DailyAdviceRepository) Upsert(ctx context.Context, userID int64, day, advice, eventsSig string) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO user_daily_advice (user_id, day, advice, events_sig)
		VALUES ($1, $2::date, $3, $4)
		ON CONFLICT (user_id, day) DO UPDATE SET
			advice = EXCLUDED.advice,
			events_sig = EXCLUDED.events_sig,
			updated_at = NOW()
	`, userID, day, advice, eventsSig)
	return err
}
