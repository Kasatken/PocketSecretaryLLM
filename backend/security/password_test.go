package security

import (
	"strings"
	"testing"
)

func TestHashAndCheckPassword(t *testing.T) {
	hash, err := HashPassword("supersecret123")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}

	if !CheckPassword(hash, "supersecret123") {
		t.Fatal("expected password to match hash")
	}
	if CheckPassword(hash, "wrong-password") {
		t.Fatal("expected wrong password to fail")
	}
}

// Русская буква — два байта, а bcrypt берёт не больше 72: раньше пароль из 37 букв ломал регистрацию.
func TestLongPassword(t *testing.T) {
	long := strings.Repeat("пароль", 10)
	hash, err := HashPassword(long)
	if err != nil {
		t.Fatalf("длинный пароль не принят: %v", err)
	}
	if !CheckPassword(hash, long) {
		t.Error("длинный пароль не подошёл к своему хешу")
	}
	// Различие за 72-м байтом тоже считается: иначе подошёл бы любой пароль с тем же началом.
	if CheckPassword(hash, long+"!") || CheckPassword(hash, long[:72]) {
		t.Error("подошёл другой пароль с тем же началом")
	}
}

// У вошедших через Google и Telegram пароля нет: пустой хеш не должен подходить ни к чему.
func TestEmptyHashMatchesNothing(t *testing.T) {
	for _, p := range []string{"", "password", strings.Repeat("я", 60)} {
		if CheckPassword("", p) {
			t.Errorf("пустой хеш подошёл к %q", p)
		}
	}
}
