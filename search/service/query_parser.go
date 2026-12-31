package service

import (
	"regexp"

	"github.com/3dev/search/model"
)

var separatorRegex = regexp.MustCompile(`(?i)(?:\s+\band\b\s+|\s*[,&]\s*)`)

// ParseSearchQuery splits a user query on case-insensitive word-boundary "and", commas, or "&",
// normalizes each person name, removes empties, and deduplicates while preserving order.
func ParseSearchQuery(raw string) []string {
	cleaned := model.NormalizeName(raw)
	if cleaned == "" {
		return []string{}
	}
	parts := separatorRegex.Split(cleaned, -1)
	seen := make(map[string]struct{}, len(parts))
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		norm := model.NormalizeName(part)
		if norm == "" {
			continue
		}
		if _, exists := seen[norm]; exists {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	return out
}
