package recipes

import (
	"strings"
	"testing"
)

func TestDiffLines_KeepsCommonLines(t *testing.T) {
	for name, tt := range map[string]struct{ before, after, want string }{
		"same":          {"a|b", "a|b", " a| b"},
		"added first":   {"", "a|b", "+a|+b"},
		"all removed":   {"a|b", "", "-a|-b"},
		"replaced":      {"a|b|c", "a|x|c", " a|-b|+x| c"},
		"inserted":      {"a|c", "a|b|c", " a|+b| c"},
		"repeated line": {"a|a", "a|a|a", " a| a|+a"},
		"moved":         {"a|b|c", "b|c|a", "-a| b| c|+a"},
		"several":       {"a|b|c|d|e", "a|x|c|e|f", " a|-b|+x| c|-d| e|+f"},
	} {
		t.Run(name, func(t *testing.T) {
			split := func(text string) []string { return splitLines(strings.ReplaceAll(text, "|", "\n")) }
			var got []string
			for _, line := range diffLines(split(tt.before), split(tt.after)) {
				prefix := " "
				if line.IsAdded {
					prefix = "+"
				} else if line.IsRemoved {
					prefix = "-"
				}
				got = append(got, prefix+line.Text)
			}
			if joined := strings.Join(got, "|"); joined != tt.want {
				t.Errorf("expected %q, got %q", tt.want, joined)
			}
		})
	}
}

func TestDiffLines_ReplacesEverythingWhenTextsAreTooLongToCompare(t *testing.T) {
	before := splitLines(strings.Repeat("a\nb\n", 1000))
	after := splitLines(strings.Repeat("b\nc\n", 1000))

	if got := len(diffLines(before, after)); got != 2000+2000+1 {
		t.Errorf("expected all lines and the common last one, got %d", got)
	}
}
