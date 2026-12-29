package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSessionCookie_Set_ProtectsCookieDependingOnMode(t *testing.T) {
	tests := map[string]struct {
		isDevelopment bool
		wantName      string
		wantSecure    bool
	}{
		"production":  {false, "__Secure-session", true},
		"development": {true, "session", false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			NewSessionCookie(tt.isDevelopment).Set(rec, "test-session-id", 110*time.Minute)

			cookies := rec.Result().Cookies()
			if len(cookies) != 1 {
				t.Fatalf("expected one cookie, got %v", cookies)
			}
			cookie := cookies[0]
			if cookie.Name != tt.wantName || cookie.Secure != tt.wantSecure || cookie.Value != "test-session-id" {
				t.Errorf("unexpected cookie: %v", cookie)
			}
			if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode || cookie.Path != "/" {
				t.Errorf("expected an HttpOnly cookie with SameSite Strict for all paths, got %v", cookie)
			}
			if cookie.MaxAge != 110*60 {
				t.Errorf("expected the cookie to last as long as the session, got %d seconds", cookie.MaxAge)
			}
		})
	}
}

func TestSessionCookie_Clear_SetsExpiredCookieToRemoveIt(t *testing.T) {
	rec := httptest.NewRecorder()
	NewSessionCookie(true).Clear(rec)

	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected cookie to be set")
	}

	cookie := cookies[0]
	if cookie.Value != "" {
		t.Errorf("expected empty value, got %s", cookie.Value)
	}
	if cookie.MaxAge != -1 {
		t.Errorf("expected MaxAge -1, got %d", cookie.MaxAge)
	}
}

func TestSessionCookie_SessionID_ExtractsSessionIDFromCookie(t *testing.T) {
	t.Run("returns session ID when cookie is present", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(&http.Cookie{Name: "session", Value: "my-session-id"})

		sessionID, err := NewSessionCookie(true).SessionID(req)
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if sessionID != "my-session-id" {
			t.Errorf("expected 'my-session-id', got %s", sessionID)
		}
	})

	t.Run("returns error when cookie is missing", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)

		_, err := NewSessionCookie(true).SessionID(req)
		if err == nil {
			t.Fatal("expected error, got nil")
		}
	})
}

func TestGetClientIP_UsesOnlyTrustedSources(t *testing.T) {
	tests := []struct {
		name       string
		headers    map[string]string
		remoteAddr string
		expected   string
	}{
		{
			name:       "returns IP from X-Real-IP header",
			headers:    map[string]string{"X-Real-IP": "198.51.100.178"},
			remoteAddr: "192.168.1.1:12345",
			expected:   "198.51.100.178",
		},
		{
			name:       "ignores spoofed X-Forwarded-For when X-Real-IP is present",
			headers:    map[string]string{"X-Forwarded-For": "1.2.3.4", "X-Real-IP": "5.6.7.8"},
			remoteAddr: "192.168.1.1:12345",
			expected:   "5.6.7.8",
		},
		{
			name:       "ignores spoofed X-Forwarded-For when X-Real-IP is missing",
			headers:    map[string]string{"X-Forwarded-For": "1.2.3.4"},
			remoteAddr: "192.168.1.1:12345",
			expected:   "192.168.1.1",
		},
		{
			name:       "ignores comma-separated X-Forwarded-For",
			headers:    map[string]string{"X-Forwarded-For": "1.2.3.4, 5.6.7.8"},
			remoteAddr: "192.168.1.1:12345",
			expected:   "192.168.1.1",
		},
		{
			name:       "falls back to RemoteAddr when X-Real-IP is comma-separated",
			headers:    map[string]string{"X-Real-IP": "1.2.3.4, 5.6.7.8"},
			remoteAddr: "192.168.1.1:12345",
			expected:   "192.168.1.1",
		},
		{
			name:       "falls back to RemoteAddr when X-Real-IP is not an IP",
			headers:    map[string]string{"X-Real-IP": "not-an-ip"},
			remoteAddr: "192.168.1.1:12345",
			expected:   "192.168.1.1",
		},
		{
			name:       "normalises IPv6 notation",
			headers:    map[string]string{"X-Real-IP": "2001:DB8:0:0:0:0:0:1"},
			remoteAddr: "192.168.1.1:12345",
			expected:   "2001:db8::1",
		},
		{
			name:       "strips port from IPv6 RemoteAddr",
			remoteAddr: "[::1]:54321",
			expected:   "::1",
		},
		{
			name:       "returns RemoteAddr unchanged when it has no port",
			remoteAddr: "127.0.0.1",
			expected:   "127.0.0.1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.RemoteAddr = tt.remoteAddr
			for k, v := range tt.headers {
				req.Header.Set(k, v)
			}

			result := GetClientIP(req)
			if result != tt.expected {
				t.Errorf("expected %s, got %s", tt.expected, result)
			}
		})
	}
}
