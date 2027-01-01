package config

import (
	"strings"
	"testing"
)

// Сервер с HTTPS не должен подняться без шифрования токенов: предупреждение в журнале легко не заметить.
func TestValidate(t *testing.T) {
	good := strings.Repeat("0a", 32)
	cases := []struct {
		name, secure, key, access string
		ok                        bool
	}{
		{"боевой сервер с ключом", "true", good, "s1", true},
		{"боевой сервер без ключа", "true", "", "s1", false},
		{"ключ короче нужного", "true", good[:60], "s1", false},
		{"заглушка из примера настроек", "true", "<заполните>", "s1", false},
		{"опечатка в ключе при локальном запуске", "false", "zz" + good[2:], "s1", false},
		{"локальный запуск без ключа", "false", "", "s1", true},
		{"секрет по умолчанию", "false", good, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("COOKIE_SECURE", c.secure)
			t.Setenv("TOKEN_ENCRYPTION_KEY", c.key)
			t.Setenv("JWT_ACCESS_SECRET", c.access)
			t.Setenv("JWT_REFRESH_SECRET", "s2")
			err := Load().Validate()
			if (err == nil) != c.ok {
				t.Fatalf("ошибка %v, ожидался запуск: %v", err, c.ok)
			}
			if err != nil && c.key != "" && strings.Contains(err.Error(), c.key) {
				t.Error("значение ключа попало в текст ошибки")
			}
		})
	}
}
