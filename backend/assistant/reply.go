package assistant

import (
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// modelTask — дело в том виде, в каком его возвращает модель.
type modelTask struct {
	Title           string   `json:"title"`
	Date            string   `json:"date"`
	Time            string   `json:"time"`
	EndTime         string   `json:"end_time"`
	DurationMinutes looseInt `json:"duration_minutes"`
	IsFixedTime     looseInt `json:"is_fixed_time"` // 0 или 1
	Priority        string   `json:"priority"`
	Context         string   `json:"context"`
	Subtasks        []string `json:"subtasks"`
	Reasoning       string   `json:"reasoning"`
	Kind            string   `json:"kind"` // task или break
}

// looseInt принимает 60, 60.0, "60", true и null: из-за кавычек вокруг числа
// не стоит отправлять модели второй платный запрос на починку.
type looseInt int

func (n *looseInt) UnmarshalJSON(raw []byte) error {
	s := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	switch strings.ToLower(s) {
	case "", "null", "false", "нет":
		*n = 0
		return nil
	case "true", "да":
		*n = 1
		return nil
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || f < 0 || f > 1e6 {
		*n = 0 // «около часа»: значение по умолчанию лучше потерянной задачи
		return nil
	}
	*n = looseInt(f)
	return nil
}

func (t *modelTask) isBreak() bool { return strings.EqualFold(strings.TrimSpace(t.Kind), "break") }

var (
	greedyArray  = regexp.MustCompile(`(?s)\[[\s\S]*\]`)
	greedyObject = regexp.MustCompile(`(?s)\{[\s\S]*\}`)
	fence        = regexp.MustCompile("(?s)```(?:json|JSON)?\\s*\n?(.*?)```")
	// danglingComma — «},]»: самая частая помарка моделей, чинится без второго запроса.
	danglingComma = regexp.MustCompile(`,(\s*[\]}])`)
)

// parseReply достаёт дела из ответа модели. Модель обязана вернуть чистый JSON-массив, но на практике
// добавляет обёртки, пояснения или один объект вместо массива — разбираем и такое.
func parseReply(content string) ([]modelTask, error) {
	s := cleanReply(content)
	var arr []modelTask
	if err := json.Unmarshal([]byte(s), &arr); err == nil && arr != nil {
		return arr, nil // пустой список — тоже ответ: дел в сообщении нет
	}
	s = danglingComma.ReplaceAllString(s, "$1")
	if err := json.Unmarshal([]byte(s), &arr); err == nil && arr != nil {
		return arr, nil
	}
	var one modelTask
	if err := json.Unmarshal([]byte(s), &one); err == nil {
		if one.Title != "" || one.Date != "" {
			return []modelTask{one}, nil
		}
	}
	if m, ok := balancedArray(s); ok {
		if err := json.Unmarshal([]byte(m), &arr); err == nil && len(arr) > 0 {
			return arr, nil
		}
	}
	// Дальше ищется одиночный объект. Если это обломок списка, брать из него первое дело нельзя:
	// остальные пропали бы молча. Пусть модель починит ответ целиком.
	if a, o := strings.Index(s, "["), strings.Index(s, "{"); a >= 0 && a < o {
		return nil, errors.New("список дел повреждён")
	}
	if m, ok := balancedObject(s); ok {
		if err := json.Unmarshal([]byte(m), &one); err == nil {
			if one.Title != "" || one.Date != "" {
				return []modelTask{one}, nil
			}
		}
	}
	// Резерв: жадный поиск (как раньше), если скобки сбалансированы иначе
	if m := greedyArray.FindString(s); m != "" {
		if err := json.Unmarshal([]byte(m), &arr); err == nil && len(arr) > 0 {
			return arr, nil
		}
	}
	if m := greedyObject.FindString(s); m != "" {
		if err := json.Unmarshal([]byte(m), &one); err == nil {
			if one.Title != "" || one.Date != "" {
				return []modelTask{one}, nil
			}
		}
	}
	for _, chunk := range fencedChunks(content) {
		t := cleanReply(chunk)
		if err := json.Unmarshal([]byte(t), &arr); err == nil && len(arr) > 0 {
			return arr, nil
		}
		if err := json.Unmarshal([]byte(t), &one); err == nil && (one.Title != "" || one.Date != "") {
			return []modelTask{one}, nil
		}
		if m, ok := balancedArray(t); ok {
			if err := json.Unmarshal([]byte(m), &arr); err == nil && len(arr) > 0 {
				return arr, nil
			}
		}
	}
	return nil, errors.New("не удалось распознать JSON")
}

// cleanReply убирает BOM, лишние кавычки вокруг всего ответа и обрамление ```…``` в начале/конце.
func cleanReply(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 3 && s[0] == 0xef && s[1] == 0xbb && s[2] == 0xbf {
		s = strings.TrimSpace(s[3:])
	}
	s = stripMarkdownFence(s)
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		if u, err := strconv.Unquote(s); err == nil {
			s = strings.TrimSpace(u)
		}
	}
	return s
}

// fencedChunks вытаскивает содержимое каждого блока ```…``` (часто модель пишет текст, затем код).
func fencedChunks(s string) []string {
	ms := fence.FindAllStringSubmatch(s, -1)
	out := make([]string, 0, len(ms))
	for _, m := range ms {
		if len(m) > 1 && strings.TrimSpace(m[1]) != "" {
			out = append(out, strings.TrimSpace(m[1]))
		}
	}
	return out
}

// balancedArray — сбалансированный фрагмент массива с учётом строк в кавычках.
func balancedArray(s string) (string, bool) {
	i := strings.Index(s, "[")
	if i < 0 {
		return "", false
	}
	depth := 0
	inString := false
	escape := false
	for j := i; j < len(s); j++ {
		c := s[j]
		if escape {
			escape = false
			continue
		}
		if inString {
			if c == '\\' {
				escape = true
				continue
			}
			if c == '"' {
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '[':
			depth++
		case ']':
			depth--
			if depth == 0 {
				return s[i : j+1], true
			}
		}
	}
	return "", false
}

// balancedObject — один верхнеуровневый объект { … }.
func balancedObject(s string) (string, bool) {
	i := strings.Index(s, "{")
	if i < 0 {
		return "", false
	}
	depth := 0
	inString := false
	escape := false
	for j := i; j < len(s); j++ {
		c := s[j]
		if escape {
			escape = false
			continue
		}
		if inString {
			if c == '\\' {
				escape = true
				continue
			}
			if c == '"' {
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[i : j+1], true
			}
		}
	}
	return "", false
}

func stripMarkdownFence(s string) string {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "```") {
		s = strings.TrimPrefix(s, "```")
		s = strings.TrimSpace(s)
		if len(s) >= 4 && strings.EqualFold(s[:4], "json") {
			if idx := strings.Index(s, "\n"); idx >= 0 {
				s = strings.TrimSpace(s[idx+1:])
			}
		}
		if idx := strings.LastIndex(s, "```"); idx >= 0 {
			s = strings.TrimSpace(s[:idx])
		}
	}
	return strings.TrimSpace(s)
}
