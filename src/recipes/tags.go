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

func TagNames(tags []Tag) []string {
	names := make([]string, len(tags))
	for i, tag := range tags {
		names[i] = tag.Name
	}
	return names
}

// NewTags returns tags that aren't saved yet, for showing them in a form.
func NewTags(names []string) []Tag {
	var tags []Tag
	for _, name := range NormalizeTagNames(names) {
		tags = append(tags, Tag{Name: name})
	}
	return tags
}
