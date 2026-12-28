package utils

import "testing"

func TestSafeRedirectPath_ReturnsTargetWhenItIsALocalPath(t *testing.T) {
	targets := []string{
		"/",
		"/recipes/42",
		"/recipes/",
		"/recipes?q=apple+pie&tag=a%26b",
		"/recipes?source=https://example.com//path",
		"/recipes/42#comments",
		"/recipes?page=2#//section",
		"/recipes/caf%C3%A9",
		"/recipes/café",
		"/%5Cevil.com",
		"/evil.com",
		"/@evil.com",
	}

	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			if got := SafeRedirectPath(target); got != target {
				t.Errorf("SafeRedirectPath(%q) = %q, want it unchanged", target, got)
			}
		})
	}
}

func TestSafeRedirectPath_ReturnsRootWhenTargetIsUnsafe(t *testing.T) {
	tests := []struct {
		name   string
		target string
	}{
		{"empty", ""},
		{"relative path", "recipes"},
		{"bare host", "evil.com"},
		{"query only", "?next=/recipes"},
		{"absolute URL", "https://evil.com/"},
		{"absolute URL with uppercase scheme", "HTTPS://evil.com"},
		{"scheme without slashes", "https:evil.com"},
		{"javascript scheme", "javascript:alert(1)"},
		{"data scheme", "data:text/html,x"},
		{"protocol-relative", "//evil.com"},
		{"protocol-relative with userinfo", "//user@evil.com"},
		{"only slashes", "//"},
		{"three slashes", "///evil.com"},
		{"slash backslash", `/\evil.com`},
		{"slash backslash slash", `/\/evil.com`},
		{"two backslashes", `\\evil.com`},
		{"backslash later in path", `/recipes\..\\evil.com`},
		{"backslash in query", `/recipes?q=\`},
		{"tab between slashes", "/\t/evil.com"},
		{"newline between slashes", "/\n/evil.com"},
		{"carriage return between slashes", "/\r/evil.com"},
		{"null byte", "/\x00/evil.com"},
		{"delete character", "/\x7f/evil.com"},
		{"control character in fragment", "/recipes#\r\nX-Header: 1"},
		{"leading space", " //evil.com"},
		{"leading tab", "\t//evil.com"},
		{"dot segment before double slash", "/.//evil.com"},
		{"parent segment before double slash", "/..//evil.com"},
		{"encoded parent segment before double slash", "/%2e%2e//evil.com"},
		{"nested parent segment before double slash", "/recipes/..//evil.com"},
		{"encoded slash", "/%2Fevil.com"},
		{"invalid percent encoding", "/%zz"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := SafeRedirectPath(tt.target); got != "/" {
				t.Errorf("SafeRedirectPath(%q) = %q, want /", tt.target, got)
			}
		})
	}
}
