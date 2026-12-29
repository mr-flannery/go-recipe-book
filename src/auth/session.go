package auth

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

// SessionCookie holds the session ID in the browser.
type SessionCookie struct {
	name   string
	secure bool
}

// NewSessionCookie needs to know about development, because browsers only accept secure
// cookies via HTTPS.
func NewSessionCookie(isDevelopment bool) SessionCookie {
	if isDevelopment {
		return SessionCookie{name: "session", secure: false}
	}
	return SessionCookie{name: "__Secure-session", secure: true}
}

func (c SessionCookie) Set(w http.ResponseWriter, sessionID string, lifetime time.Duration) {
	http.SetCookie(w, c.cookie(sessionID, int(lifetime.Seconds())))
}

func (c SessionCookie) Clear(w http.ResponseWriter) {
	cookie := c.cookie("", -1)
	cookie.Expires = time.Date(1970, time.January, 1, 0, 0, 0, 0, time.UTC)
	http.SetCookie(w, cookie)
}

func (c SessionCookie) cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     c.name,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   c.secure,
		SameSite: http.SameSiteStrictMode,
	}
}

func (c SessionCookie) SessionID(r *http.Request) (string, error) {
	cookie, err := r.Cookie(c.name)
	if err != nil {
		return "", fmt.Errorf("session cookie not found: %w", err)
	}
	return cookie.Value, nil
}

// GetClientIP trusts only X-Real-IP, the header Railway documents for the client's
// remote IP and overwrites at its edge. X-Forwarded-For is ignored on purpose:
// Railway does not document which of its entries can be trusted. Without the edge
// proxy (local development) the connection's own address is used.
// https://docs.railway.com/networking/public-networking/specs-and-limits
func GetClientIP(r *http.Request) string {
	if ip := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); ip != nil {
		return ip.String()
	}

	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}

	return host
}
