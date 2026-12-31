package middleware

import (
	"net/url"
	"strings"
)

// redactQuery removes password reset tokens, because whoever can read the telemetry could use them.
func redactQuery(rawQuery string) string {
	parameters := strings.Split(rawQuery, "&")
	for i, parameter := range parameters {
		name, _, _ := strings.Cut(parameter, "=")
		if unescaped, err := url.QueryUnescape(name); err == nil && strings.EqualFold(unescaped, "token") {
			parameters[i] = name + "=REDACTED"
		}
	}
	return strings.Join(parameters, "&")
}

func redactURL(rawURL string) string {
	base, query, hasQuery := strings.Cut(rawURL, "?")
	if !hasQuery {
		return rawURL
	}
	return base + "?" + redactQuery(query)
}
