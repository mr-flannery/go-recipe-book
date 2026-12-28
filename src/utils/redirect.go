package utils

import (
	"net/url"
	"strings"
	"unicode"
)

// SafeRedirectPath returns target if it is a path on this site, and "/" otherwise.
//
// Backslashes and control characters are rejected because browsers treat "\" like "/"
// and strip tabs and newlines, so "/\evil.com" and "/\t/evil.com" both leave the site.
// "//" is rejected anywhere in the path so that resolving dot segments can't move it to the front.
func SafeRedirectPath(target string) string {
	const fallback = "/"

	if !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "//") {
		return fallback
	}
	if strings.Contains(target, `\`) || strings.ContainsFunc(target, unicode.IsControl) {
		return fallback
	}

	parsed, err := url.Parse(target)
	if err != nil || strings.Contains(parsed.Path, "//") {
		return fallback
	}
	return target
}
