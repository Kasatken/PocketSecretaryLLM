package security

import (
	"errors"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type TokenManager struct {
	accessSecret  []byte
	refreshSecret []byte
	accessTTL     time.Duration
	refreshTTL    time.Duration

	mu      sync.Mutex
	revoked map[int64]time.Time // access-токены, выданные раньше этого момента, не действуют
}

type Claims struct {
	UserID int64 `json:"uid"`
	jwt.RegisteredClaims
}

func NewTokenManager(accessSecret, refreshSecret string, accessTTL, refreshTTL time.Duration) *TokenManager {
	return &TokenManager{
		accessSecret:  []byte(accessSecret),
		refreshSecret: []byte(refreshSecret),
		accessTTL:     accessTTL,
		refreshTTL:    refreshTTL,
		revoked:       make(map[int64]time.Time),
	}
}

// SessionCut — момент «сейчас» с точностью до секунды: точнее время выдачи в JWT не хранится,
// и токен, выданный сразу после отзыва, иначе казался бы старым.
func SessionCut() time.Time { return time.Now().UTC().Truncate(time.Second) }

// RevokeAccess гасит access-токены пользователя, выданные до cut. В базу на каждый запрос не ходим:
// живут эти токены минуты, поэтому отметка нужна недолго и хватает памяти процесса.
func (m *TokenManager) RevokeAccess(userID int64, cut time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, t := range m.revoked {
		if time.Since(t) > m.accessTTL+time.Minute {
			delete(m.revoked, id)
		}
	}
	m.revoked[userID] = cut
}

func (m *TokenManager) accessRevoked(c *Claims) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	cut, ok := m.revoked[c.UserID]
	return ok && !c.IssuedSince(cut)
}

// IssuedSince — выдан ли токен не раньше cut.
func (c *Claims) IssuedSince(cut time.Time) bool {
	return c.IssuedAt != nil && !c.IssuedAt.Time.Before(cut)
}

func (m *TokenManager) IssueAccessToken(userID int64) (string, time.Time, error) {
	return m.issue(userID, m.accessTTL, m.accessSecret, subjectAccess)
}

func (m *TokenManager) IssueRefreshToken(userID int64) (string, time.Time, error) {
	return m.issue(userID, m.refreshTTL, m.refreshSecret, subjectRefresh)
}

func (m *TokenManager) ParseAccessToken(token string) (*Claims, error) {
	claims, err := m.parse(token, m.accessSecret, subjectAccess)
	if err == nil && m.accessRevoked(claims) {
		return nil, errors.New("token is revoked")
	}
	return claims, err
}

func (m *TokenManager) ParseRefreshToken(token string) (*Claims, error) {
	return m.parse(token, m.refreshSecret, subjectRefresh)
}

// Назначение токена. Проверяется при разборе: state из OAuth подписан тем же ключом, что и refresh,
// и без этой проверки его можно было бы подставить вместо сессии.
const (
	subjectAccess           = "access"
	subjectRefresh          = "refresh"
	subjectGoogleOAuthState = "google_oauth_state"
	subjectGoogleLoginState = "google_login_state"
)

// LoginState — что нужно помнить, пока человек на странице Google: входа ещё нет, опереться не на что.
type LoginState struct {
	// Nonce лежит ещё и в cookie этого браузера. Без сверки злоумышленник прислал бы ссылку на завершение
	// своего входа, и жертва записывала бы дела в чужой аккаунт.
	Nonce    string `json:"nonce"`
	New      bool   `json:"new,omitempty"` // согласия отмечены: аккаунт можно создать
	Timezone string `json:"tz,omitempty"`
	jwt.RegisteredClaims
}

// IssueGoogleLoginState — параметр state для входа через Google.
func (m *TokenManager) IssueGoogleLoginState(st LoginState, ttl time.Duration) (string, error) {
	now := time.Now().UTC()
	st.RegisteredClaims = jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(now.Add(ttl)), IssuedAt: jwt.NewNumericDate(now), Subject: subjectGoogleLoginState}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, st).SignedString(m.refreshSecret)
}

// ParseGoogleLoginState проверяет подпись, срок и назначение.
func (m *TokenManager) ParseGoogleLoginState(token string) (*LoginState, error) {
	var st LoginState
	parsed, err := jwt.ParseWithClaims(token, &st, func(*jwt.Token) (interface{}, error) { return m.refreshSecret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithSubject(subjectGoogleLoginState), jwt.WithExpirationRequired())
	if err != nil {
		return nil, err
	}
	if !parsed.Valid || st.Nonce == "" {
		return nil, errors.New("invalid login state")
	}
	return &st, nil
}

// IssueGoogleOAuthState короткоживущий JWT для параметра state в OAuth (привязка аккаунта).
func (m *TokenManager) IssueGoogleOAuthState(userID int64) (string, error) {
	expiresAt := time.Now().UTC().Add(15 * time.Minute)
	claims := Claims{
		UserID: userID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
			Subject:   subjectGoogleOAuthState,
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(m.refreshSecret)
}

func (m *TokenManager) ParseGoogleOAuthState(token string) (*Claims, error) {
	return m.parse(token, m.refreshSecret, subjectGoogleOAuthState)
}

func (m *TokenManager) issue(userID int64, ttl time.Duration, secret []byte, tokenType string) (string, time.Time, error) {
	expiresAt := time.Now().UTC().Add(ttl)
	claims := Claims{
		UserID: userID,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
			Subject:   tokenType,
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(secret)
	if err != nil {
		return "", time.Time{}, err
	}
	return signed, expiresAt, nil
}

func (m *TokenManager) parse(token string, secret []byte, subject string) (*Claims, error) {
	parsed, err := jwt.ParseWithClaims(token, &Claims{}, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return secret, nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := parsed.Claims.(*Claims)
	if !ok || !parsed.Valid {
		return nil, errors.New("invalid token")
	}
	if claims.Subject != subject {
		return nil, errors.New("token is issued for another purpose")
	}
	return claims, nil
}
