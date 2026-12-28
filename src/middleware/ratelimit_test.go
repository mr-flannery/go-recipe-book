package middleware

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/config"
	"github.com/mr-flannery/go-recipe-book/src/templates"
)

type fakeClock struct{ current time.Time }

func (c *fakeClock) advance(d time.Duration) { c.current = c.current.Add(d) }

func newTestLimiter(requests int, window time.Duration) (*RateLimiter, *fakeClock) {
	clock := &fakeClock{current: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	limiter := NewRateLimiter(config.RateLimit{Requests: requests, Window: window})
	limiter.now = func() time.Time { return clock.current }
	return limiter, clock
}

func assertAllowed(t *testing.T, limiter *RateLimiter, key string, expected bool) {
	t.Helper()
	if allowed, _ := limiter.Allow(key); allowed != expected {
		t.Fatalf("Allow(%q) = %v, expected %v", key, allowed, expected)
	}
}

func TestRateLimiter_AllowsThenBlocksThenRecoversWhenTimePasses(t *testing.T) {
	limiter, clock := newTestLimiter(2, 10*time.Minute)

	assertAllowed(t, limiter, "a", true)
	assertAllowed(t, limiter, "a", true)
	allowed, retryAfter := limiter.Allow("a")
	if allowed || retryAfter != 5*time.Minute {
		t.Fatalf("expected block with 5m retry, got allowed=%v retryAfter=%v", allowed, retryAfter)
	}

	clock.advance(4 * time.Minute)
	assertAllowed(t, limiter, "a", false)
	clock.advance(time.Minute + time.Second)
	assertAllowed(t, limiter, "a", true)
	assertAllowed(t, limiter, "a", false)

	clock.advance(10 * time.Minute)
	assertAllowed(t, limiter, "a", true)
	assertAllowed(t, limiter, "a", true)
	assertAllowed(t, limiter, "a", false)
}

func TestRateLimiter_EvictsEntriesWhenIdleForWholeWindow(t *testing.T) {
	limiter, clock := newTestLimiter(1, time.Minute)
	for i := range 50 {
		assertAllowed(t, limiter, fmt.Sprint(i), true)
	}
	clock.advance(30 * time.Second)
	assertAllowed(t, limiter, "recent", true)
	clock.advance(30 * time.Second)
	assertAllowed(t, limiter, "new", true)

	if len(limiter.entries) != 2 || limiter.recency.Len() != 2 {
		t.Errorf("expected 2 entries, got %d (list %d)", len(limiter.entries), limiter.recency.Len())
	}
	assertAllowed(t, limiter, "recent", false)
}

func TestRateLimiter_EvictsLeastRecentlyUsedWhenFull(t *testing.T) {
	limiter, _ := newTestLimiter(1, time.Minute)
	limiter.maxEntries = 2

	assertAllowed(t, limiter, "a", true)
	assertAllowed(t, limiter, "b", true)
	assertAllowed(t, limiter, "a", false)
	assertAllowed(t, limiter, "c", true)

	if len(limiter.entries) != 2 {
		t.Errorf("expected 2 entries, got %d", len(limiter.entries))
	}
	assertAllowed(t, limiter, "a", false)
	assertAllowed(t, limiter, "b", true)
}

func TestRateLimiter_AllowsExactlyTheLimitWhenUsedConcurrently(t *testing.T) {
	limiter, _ := newTestLimiter(10, time.Minute)
	var allowed atomic.Int32
	var wg sync.WaitGroup
	for range 100 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _ := limiter.Allow("a"); ok {
				allowed.Add(1)
			}
		}()
	}
	wg.Wait()

	if allowed.Load() != 10 {
		t.Errorf("expected 10 allowed requests, got %d", allowed.Load())
	}
}

func okHandler(calls *int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { *calls++ })
}

func requestFrom(realIP, forwardedFor string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/login", nil)
	req.Header.Set("X-Real-IP", realIP)
	if forwardedFor != "" {
		req.Header.Set("X-Forwarded-For", forwardedFor)
	}
	return req
}

func serve(h http.Handler, r *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestLimitByClientIP_RendersErrorPageWhenLimitIsExceeded(t *testing.T) {
	limiter, clock := newTestLimiter(1, 10*time.Minute)
	calls := 0
	h := LimitByClientIP(limiter, templates.NewRenderer(templates.Templates))(okHandler(&calls))

	if rec := serve(h, requestFrom("203.0.113.1", "")); rec.Code != http.StatusOK {
		t.Fatalf("expected first request to pass, got %d", rec.Code)
	}

	rec := serve(h, requestFrom("203.0.113.1", ""))
	if rec.Code != http.StatusTooManyRequests {
		t.Errorf("expected 429, got %d", rec.Code)
	}
	if got := rec.Header().Get("Retry-After"); got != "600" {
		t.Errorf("expected Retry-After 600, got %q", got)
	}
	for _, text := range []string{"Too Many Requests", "Please try again in 10 minutes.", "</html>"} {
		if !strings.Contains(rec.Body.String(), text) {
			t.Errorf("expected body to contain %q", text)
		}
	}
	if calls != 1 {
		t.Errorf("expected handler to run once, ran %d times", calls)
	}

	if rec := serve(h, requestFrom("203.0.113.2", "")); rec.Code != http.StatusOK {
		t.Errorf("expected other IP to pass, got %d", rec.Code)
	}

	clock.advance(10 * time.Minute)
	if rec := serve(h, requestFrom("203.0.113.1", "")); rec.Code != http.StatusOK {
		t.Errorf("expected IP to recover, got %d", rec.Code)
	}
}

func TestLimitByClientIP_BlocksWhenForwardedForIsRotated(t *testing.T) {
	limiter, _ := newTestLimiter(1, time.Minute)
	calls := 0
	h := LimitByClientIP(limiter, templates.NewRenderer(templates.Templates))(okHandler(&calls))

	serve(h, requestFrom("203.0.113.1", "1.1.1.1"))
	for _, spoofed := range []string{"2.2.2.2", "3.3.3.3, 4.4.4.4"} {
		if rec := serve(h, requestFrom("203.0.113.1", spoofed)); rec.Code != http.StatusTooManyRequests {
			t.Errorf("X-Forwarded-For %q bypassed the limit, got %d", spoofed, rec.Code)
		}
	}
}

func TestClientIPKey_GroupsAddressesWhenInSameIPv6Prefix(t *testing.T) {
	if clientIPKey("2001:db8:1:2::1") != clientIPKey("2001:db8:1:2:ffff::9") {
		t.Error("expected addresses in the same /64 to share a key")
	}
	if clientIPKey("2001:db8:1:2::1") == clientIPKey("2001:db8:1:3::1") {
		t.Error("expected different /64 prefixes to have different keys")
	}
	if clientIPKey("203.0.113.1") == clientIPKey("203.0.113.2") {
		t.Error("expected different IPv4 addresses to have different keys")
	}
}

func forgotPasswordRequest(email string) *http.Request {
	body := strings.NewReader(url.Values{"email": {email}}.Encode())
	req := httptest.NewRequest(http.MethodPost, "/forgot-password", body)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

func TestLimitByEmail_UsesLimitedHandlerWhenSameAddressIsRepeated(t *testing.T) {
	limiter, clock := newTestLimiter(1, time.Hour)
	sent, limited := 0, 0
	h := LimitByEmail(limiter, okHandler(&limited))(okHandler(&sent))

	serve(h, forgotPasswordRequest("user@example.com"))
	serve(h, forgotPasswordRequest(" USER@example.com "))
	if sent != 1 || limited != 1 {
		t.Fatalf("expected 1 sent and 1 limited, got %d and %d", sent, limited)
	}

	serve(h, forgotPasswordRequest("other@example.com"))
	if sent != 2 {
		t.Errorf("expected other address to pass, got %d sent", sent)
	}

	clock.advance(time.Hour)
	serve(h, forgotPasswordRequest("user@example.com"))
	if sent != 3 {
		t.Errorf("expected address to recover, got %d sent", sent)
	}
}
