package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"

	"pocketsecret/models"
)

var ErrUserExists = errors.New("user exists")

type UserRepository struct {
	db *sql.DB
}

func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

// userColumns — поля в том порядке, в каком их читает scanUser.
const userColumns = `id, email, password_hash, display_name, avatar_url, bio,
	personalization_note, chronotype, timezone,
	experience_points, level, plan, created_at, updated_at, last_login_at, sessions_valid_after`

func scanUser(row interface {
	Scan(dest ...interface{}) error
}) (*models.User, error) {
	var u models.User
	var last sql.NullTime
	err := row.Scan(
		&u.ID,
		&u.Email,
		&u.PasswordHash,
		&u.DisplayName,
		&u.AvatarURL,
		&u.Bio,
		&u.PersonalizationNote,
		&u.Chronotype,
		&u.Timezone,
		&u.ExperiencePoints,
		&u.Level,
		&u.Plan,
		&u.CreatedAt,
		&u.UpdatedAt,
		&last,
		&u.SessionsValidAfter,
	)
	if err != nil {
		return nil, err
	}
	if last.Valid {
		t := last.Time
		u.LastLoginAt = &t
	}
	return &u, nil
}

func (r *UserRepository) Create(ctx context.Context, email, passwordHash, displayName, timezone string) (*models.User, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	row := r.db.QueryRowContext(ctx, `
		INSERT INTO users (email, password_hash, display_name, timezone)
		VALUES ($1, $2, $3, $4)
		RETURNING `+userColumns+`
	`, email, passwordHash, displayName, timezone)
	u, err := scanUser(row)
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			return nil, ErrUserExists
		}
		return nil, err
	}
	return u, nil
}

func (r *UserRepository) FindByEmail(ctx context.Context, email string) (*models.User, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	row := r.db.QueryRowContext(ctx, `
		SELECT `+userColumns+`
		FROM users WHERE email = $1
	`, email)
	u, err := scanUser(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return u, nil
}

// FindByGoogleSub ищет того, кто входит этим аккаунтом Google.
func (r *UserRepository) FindByGoogleSub(ctx context.Context, sub string) (*models.User, error) {
	u, err := scanUser(r.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE google_sub = $1`, sub))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return u, err
}

// CreateGoogle заводит пользователя, пришедшего через Google. Пароля у него нет: пустой хеш не подходит ни к чему.
func (r *UserRepository) CreateGoogle(ctx context.Context, sub, email, displayName, timezone string) (*models.User, error) {
	u, err := scanUser(r.db.QueryRowContext(ctx, `
		INSERT INTO users (google_sub, email, password_hash, display_name, timezone, join_source)
		VALUES ($1, $2, '', $3, $4, 'google')
		RETURNING `+userColumns, sub, strings.TrimSpace(strings.ToLower(email)), displayName, timezone))
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" {
		return nil, ErrUserExists
	}
	return u, err
}

// GiveToGoogle отдаёт аккаунт владельцу почты, который подтвердил её через Google. Почту при регистрации никто
// не проверял, поэтому завести аккаунт на неё мог кто угодно: прежний пароль и прежние сессии перестают действовать.
// false — этот аккаунт уже открывается другим Google.
func (r *UserRepository) GiveToGoogle(ctx context.Context, userID int64, sub string, now time.Time) (bool, error) {
	res, err := r.db.ExecContext(ctx, `
		UPDATE users SET google_sub = $2, password_hash = '', sessions_valid_after = $3, updated_at = NOW()
		WHERE id = $1 AND google_sub IS NULL
	`, userID, sub, now)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// Delete удаляет аккаунт и всё, что к нему привязано. События в Google Календаре не трогает: они принадлежат человеку.
func (r *UserRepository) Delete(ctx context.Context, userID int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// Пространство общее: уход создателя не должен стереть его у остальных. Оно переходит к координатору,
	// а если его нет — к тому, кто вступил раньше. Пустые пространства удалятся вместе с аккаунтом.
	if _, err := tx.ExecContext(ctx, `
		WITH heirs AS (
			SELECT DISTINCT ON (m.space_id) m.space_id, m.user_id
			FROM space_members m JOIN spaces s ON s.id = m.space_id
			WHERE s.created_by = $1 AND m.user_id <> $1
			ORDER BY m.space_id, (m.role = 'coordinator') DESC, m.created_at, m.user_id
		), promoted AS (
			UPDATE space_members m SET role = 'coordinator', share_access = 'full'
			FROM heirs WHERE m.space_id = heirs.space_id AND m.user_id = heirs.user_id
		)
		UPDATE spaces SET created_by = heirs.user_id, updated_at = NOW()
		FROM heirs WHERE spaces.id = heirs.space_id
	`, userID); err != nil {
		return fmt.Errorf("hand over spaces: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM users WHERE id = $1`, userID); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *UserRepository) FindByTelegramID(ctx context.Context, telegramID int64) (*models.User, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT `+userColumns+`
		FROM users WHERE telegram_id = $1
	`, telegramID)
	u, err := scanUser(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return u, nil
}

// CreateTelegram заводит пользователя, пришедшего из бота. email и password_hash в схеме
// NOT NULL, поэтому заполняются синтетически: войти паролем в такой аккаунт нельзя —
// пустой хеш не совпадёт ни с одним паролем. invitedBy и joinSource нужны для k-фактора.
// При гонке двух /start возвращает ErrUserExists — вызывающему следует перечитать по telegram_id.
func (r *UserRepository) CreateTelegram(ctx context.Context, telegramID int64, username, displayName string, invitedBy *int64, joinSource string) (*models.User, error) {
	email := fmt.Sprintf("tg%d@telegram.local", telegramID)
	row := r.db.QueryRowContext(ctx, `
		INSERT INTO users (email, password_hash, display_name, telegram_id, telegram_username, invited_by, join_source)
		VALUES ($1, '', $2, $3, $4, $5, $6)
		RETURNING `+userColumns+`
	`, email, displayName, telegramID, username, invitedBy, joinSource)
	u, err := scanUser(row)
	if err != nil {
		var pqErr *pq.Error
		if errors.As(err, &pqErr) && pqErr.Code == "23505" {
			return nil, ErrUserExists
		}
		return nil, err
	}
	return u, nil
}

func (r *UserRepository) FindByID(ctx context.Context, id int64) (*models.User, error) {
	row := r.db.QueryRowContext(ctx, `
		SELECT `+userColumns+`
		FROM users WHERE id = $1
	`, id)
	u, err := scanUser(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return u, nil
}

// TelegramIDByUserID возвращает telegram_id пользователя; 0 — если аккаунт заведён не из бота
// (тогда написать ему в личку нельзя).
func (r *UserRepository) TelegramIDByUserID(ctx context.Context, userID int64) (int64, error) {
	var id sql.NullInt64
	err := r.db.QueryRowContext(ctx, `SELECT telegram_id FROM users WHERE id = $1`, userID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return id.Int64, nil
}

func (r *UserRepository) TouchLogin(ctx context.Context, userID int64) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE users SET last_login_at = NOW(), updated_at = NOW() WHERE id = $1
	`, userID)
	return err
}

func (r *UserRepository) SetPlan(ctx context.Context, userID int64, plan string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE users SET plan = $2, updated_at = NOW() WHERE id = $1
	`, userID, plan)
	return err
}

func (r *UserRepository) UpdateProfile(ctx context.Context, user *models.User) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE users SET display_name = $2, bio = $3, personalization_note = $4, chronotype = $5, timezone = $6, updated_at = NOW() WHERE id = $1
	`, user.ID, user.DisplayName, user.Bio, user.PersonalizationNote, user.Chronotype, user.Timezone)
	return err
}

func (r *UserRepository) SetAvatarURL(ctx context.Context, userID int64, url string) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE users SET avatar_url = $2, updated_at = NOW() WHERE id = $1
	`, userID, url)
	return err
}

// ExperienceLeaderboardPosition returns 1-based rank by total XP (ties share the same rank).
func (r *UserRepository) ExperienceLeaderboardPosition(ctx context.Context, userID int64) (rank int64, totalUsers int64, err error) {
	var xp int64
	err = r.db.QueryRowContext(ctx, `SELECT experience_points FROM users WHERE id = $1`, userID).Scan(&xp)
	if err != nil {
		return 0, 0, err
	}
	err = r.db.QueryRowContext(ctx, `
		SELECT
			(SELECT COUNT(*)::bigint FROM users WHERE experience_points > $1) + 1,
			(SELECT COUNT(*)::bigint FROM users)
	`, xp).Scan(&rank, &totalUsers)
	if err != nil {
		return 0, 0, err
	}
	return rank, totalUsers, nil
}
