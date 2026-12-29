package recipes

import (
	"strings"
	"unicode/utf8"
)

// SummarySourceLength is the number of characters of the instructions, not counting leading
// whitespace, that Summarize needs.
const SummarySourceLength = 500

// Summarize returns the first line of the instructions without
// markdown list or heading markers, shortened to about 80 characters.
func Summarize(instructionsMD string) string {
	if instructionsMD == "" {
		return ""
	}
	text := strings.TrimSpace(instructionsMD)
	lines := strings.SplitN(text, "\n", 2)
	firstLine := strings.TrimSpace(lines[0])
	firstLine = strings.TrimPrefix(firstLine, "#")
	firstLine = strings.TrimPrefix(firstLine, "-")
	firstLine = strings.TrimPrefix(firstLine, "*")
	firstLine = strings.TrimSpace(firstLine)
	if len(firstLine) > 0 && firstLine[0] >= '0' && firstLine[0] <= '9' {
		if idx := strings.Index(firstLine, "."); idx != -1 && idx < 4 {
			firstLine = strings.TrimSpace(firstLine[idx+1:])
		}
	}
	if utf8.RuneCountInString(firstLine) <= 80 {
		return firstLine
	}
	runes := []rune(firstLine)
	truncated := string(runes[:80])
	if lastSpace := strings.LastIndex(truncated, " "); lastSpace > 60 {
		truncated = truncated[:lastSpace]
	}
	return truncated + "..."
}

// CountIngredients counts the lines that start with a list marker or a digit.
func CountIngredients(ingredientsMD string) int {
	count := 0
	for line := range strings.Lines(ingredientsMD) {
		line = strings.TrimSpace(line)
		if line != "" && strings.ContainsRune("-*0123456789", rune(line[0])) {
			count++
		}
	}
	return count
}
