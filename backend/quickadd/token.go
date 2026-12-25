package quickadd

import (
	"strings"
	"unicode"
)

type tokenKind uint8

const (
	kindWord  tokenKind = iota // буквы
	kindNum                    // цифры
	kindPunct                  // один знак препинания или символ
	kindBreak                  // перевод строки или «;» — жёсткая граница между делами
)

// mark — чем занят токен. Свободные токены (markNone) составляют название дела.
type mark uint8

const (
	markNone mark = iota
	markDate
	markTime
	markDeadline
	markPart
	markDuration
	markPriority
	markFiller // вводные слова: в название не идут, в подсветку тоже
)

type token struct {
	kind tokenKind
	raw  string // как написал пользователь
	norm string // нижний регистр, ё→е, любое тире→«-»
	num  int    // значение для kindNum; -1, если число слишком длинное
	from int    // границы в рунах исходного текста: [from, to)
	to   int
	gap  bool // перед токеном был пробел (или начало текста)
	mark mark
}

// tokenize режет текст на слова, числа и знаки. Пробелы токенами не становятся,
// но запоминаются в gap: «30мин» и «30 мин» — это одно и то же, а «1с» и «1 с» — нет.
func tokenize(text string) []token {
	rs := []rune(text)
	out := make([]token, 0, len(rs)/4+4)
	gap := true
	for i := 0; i < len(rs); {
		r := rs[i]
		switch {
		case r == ';' && i > 0 && isDigit(rs[i-1]) && i+2 < len(rs) && isDigit(rs[i+1]) && isDigit(rs[i+2]):
			// «17;30» — промах мимо двоеточия, а не граница между делами
			out = append(out, token{kind: kindPunct, raw: ";", norm: ":", from: i, to: i + 1, gap: gap})
			gap = false
			i++
		case r == '\n' || r == ';':
			out = append(out, token{kind: kindBreak, raw: string(r), norm: string(r), from: i, to: i + 1, gap: gap})
			gap = true
			i++
		case unicode.IsSpace(r):
			gap = true
			i++
		case unicode.IsLetter(r):
			j := i + 1
			for j < len(rs) && (unicode.IsLetter(rs[j]) || unicode.Is(unicode.Mn, rs[j])) {
				j++
			}
			raw := string(rs[i:j])
			out = append(out, token{kind: kindWord, raw: raw, norm: normalizeWord(raw), from: i, to: j, gap: gap})
			gap = false
			i = j
		case r >= '0' && r <= '9':
			j := i + 1
			for j < len(rs) && rs[j] >= '0' && rs[j] <= '9' {
				j++
			}
			raw := string(rs[i:j])
			out = append(out, token{kind: kindNum, raw: raw, norm: raw, num: atoiSmall(raw), from: i, to: j, gap: gap})
			gap = false
			i = j
		default:
			norm := string(r)
			switch r {
			case '–', '—', '−', '‑', '‒':
				norm = "-"
			}
			out = append(out, token{kind: kindPunct, raw: string(r), norm: norm, from: i, to: i + 1, gap: gap})
			gap = false
			i++
		}
	}
	return out
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

func normalizeWord(s string) string {
	return strings.ReplaceAll(strings.ToLower(s), "ё", "е")
}

// atoiSmall — число до 6 знаков; всё, что длиннее, заведомо не время и не дата.
func atoiSmall(s string) int {
	if len(s) > 6 {
		return -1
	}
	n := 0
	for i := 0; i < len(s); i++ {
		n = n*10 + int(s[i]-'0')
	}
	return n
}
