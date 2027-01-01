package security

import (
	"crypto/sha256"
	"encoding/base64"

	"golang.org/x/crypto/bcrypt"
)

// bcryptMax — больше байт bcrypt не принимает. Русская буква занимает два, поэтому предел наступает уже на 37-й.
const bcryptMax = 72

// bcryptInput сжимает длинный пароль до отпечатка: вместо отказа человек может взять фразу любой длины.
// Короткие пароли идут как есть, поэтому хеши, сохранённые раньше, остаются верными.
func bcryptInput(password string) []byte {
	if len(password) <= bcryptMax {
		return []byte(password)
	}
	sum := sha256.Sum256([]byte(password))
	return []byte(base64.StdEncoding.EncodeToString(sum[:])) // base64, а не байты: на нулевом байте bcrypt остановился бы
}

func HashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword(bcryptInput(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), bcryptInput(password)) == nil
}
