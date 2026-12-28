package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/config"
	"github.com/mr-flannery/go-recipe-book/src/store"
)

const (
	sessionIDLength = 32
	sessionDuration = 24 * time.Hour
)

func cookieSettings() (string, bool) {
	config := config.GetConfig()

	if config.Environment.Mode == "development" {
		return "session", false
	} else {
		return "__Secure-session", true
	}
}

type Session struct {
	ID        string
	UserID    int
	CreatedAt time.Time
	ExpiresAt time.Time
	IPAddress string
	UserAgent string
}

func CreateSession(ctx context.Context, authStore store.AuthStore, userID int, ipAddress, userAgent string) (*Session, error) {
	sessionID, err := generateSecureSessionID()
	if err != nil {
		return nil, fmt.Errorf("failed to generate session ID: %w", err)
	}

	now := time.Now()
	expiresAt := now.Add(sessionDuration)

	session := &Session{
		ID:        sessionID,
		UserID:    userID,
		CreatedAt: now,
		ExpiresAt: expiresAt,
		IPAddress: ipAddress,
		UserAgent: userAgent,
	}

	storeSession := &store.Session{
		ID:        sessionID,
		UserID:    userID,
		IPAddress: ipAddress,
		UserAgent: userAgent,
	}

	err = authStore.CreateSession(ctx, storeSession)
	if err != nil {
		return nil, err
	}

	return session, nil
}

func ValidateSession(ctx context.Context, authStore store.AuthStore, sessionID string) (*Session, error) {
	storeSession, err := authStore.GetSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	return &Session{
		ID:        storeSession.ID,
		UserID:    storeSession.UserID,
		IPAddress: storeSession.IPAddress,
		UserAgent: storeSession.UserAgent,
	}, nil
}

func InvalidateSession(ctx context.Context, authStore store.AuthStore, sessionID string) error {
	return authStore.DeleteSession(ctx, sessionID)
}

func InvalidateAllUserSessions(ctx context.Context, authStore store.AuthStore, userID int) error {
	return authStore.DeleteUserSessions(ctx, userID)
}

func CleanupExpiredSessions(ctx context.Context, authStore store.AuthStore) error {
	rowsAffected, err := authStore.DeleteExpiredSessions(ctx)
	if err != nil {
		return err
	}

	if rowsAffected > 0 {
		fmt.Printf("Cleaned up %d expired sessions\n", rowsAffected)
	}

	return nil
}

func SetSecureSessionCookie(w http.ResponseWriter, sessionID string) {
	cookieName, secure := cookieSettings()
	cookie := &http.Cookie{
		Name:     cookieName,
		Value:    sessionID,
		Path:     "/",
		MaxAge:   int(sessionDuration.Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	}

	http.SetCookie(w, cookie)
}

func ClearSessionCookie(w http.ResponseWriter) {
	cookieName, secure := cookieSettings()
	cookie := &http.Cookie{
		Name:     cookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
		Expires:  time.Date(1970, time.January, 1, 0, 0, 0, 0, time.UTC),
	}

	http.SetCookie(w, cookie)
}

func GetSessionFromRequest(r *http.Request) (string, error) {
	cookieName, _ := cookieSettings()
	cookie, err := r.Cookie(cookieName)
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

func ValidateSessionWithContext(ctx context.Context, authStore store.AuthStore, sessionID, currentIP, currentUserAgent string) (*Session, error) {
	session, err := ValidateSession(ctx, authStore, sessionID)
	if err != nil {
		return nil, err
	}

	return session, nil
}

func ExtendSession(ctx context.Context, authStore store.AuthStore, sessionID string) error {
	return authStore.ExtendSession(ctx, sessionID)
}

func generateSecureSessionID() (string, error) {
	bytes := make([]byte, sessionIDLength)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}

	return hex.EncodeToString(bytes), nil
}

func GetActiveSessionCount(ctx context.Context, authStore store.AuthStore, userID int) (int, error) {
	return authStore.GetActiveSessionCount(ctx, userID)
}
