package handlers

import "strings"

// ValidChronotype reports whether s is an allowed stored chronotype key (empty = unset).
func ValidChronotype(s string) bool {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return true
	}
	switch s {
	case "morning", "midday", "evening", "night", "balanced":
		return true
	default:
		return false
	}
}
