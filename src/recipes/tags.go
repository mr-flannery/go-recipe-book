package recipes

import "strings"

// NormalizeTagName makes tags that only differ in case or surrounding whitespace the same tag.
func NormalizeTagName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// NormalizeTagNames skips blank names.
func NormalizeTagNames(names []string) []string {
	var normalized []string
	for _, name := range names {
		if name = NormalizeTagName(name); name != "" {
			normalized = append(normalized, name)
		}
	}
	return normalized
}
