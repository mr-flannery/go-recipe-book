package middleware

import (
	"container/list"
	"context"
	"crypto/sha256"
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/config"
	"github.com/mr-flannery/go-recipe-book/src/i18n"
	"github.com/mr-flannery/go-recipe-book/src/logging"
	"github.com/mr-flannery/go-recipe-book/src/templates"
)

const maxRateLimitEntries = 10_000

// RateLimiter is an in-memory token bucket per key: a key may burst up to
// limit.Requests and regains that many evenly over limit.Window.
type RateLimiter struct {
	mu         sync.Mutex
	limit      config.RateLimit
	maxEntries int
	now        func() time.Time
	entries    map[string]*list.Element
	recency    *list.List // most recently used at the front
}

type bucket struct {
	key      string
	tokens   float64
	lastSeen time.Time
}

func NewRateLimiter(limit config.RateLimit) *RateLimiter {
	return &RateLimiter{
		limit:      limit,
		maxEntries: maxRateLimitEntries,
		now:        time.Now,
		entries:    make(map[string]*list.Element),
		recency:    list.New(),
	}
}

// Allow consumes one request for key. When the key is over its limit it
// returns false and the time until the next request will be accepted.
func (l *RateLimiter) Allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.evictIdle(now)

	burst := float64(l.limit.Requests)
	refillInterval := l.limit.Window.Seconds() / burst

	element, ok := l.entries[key]
	if ok {
		l.recency.MoveToFront(element)
	} else {
		if len(l.entries) >= l.maxEntries {
			l.remove(l.recency.Back())
		}
		element = l.recency.PushFront(&bucket{key: key, tokens: burst, lastSeen: now})
		l.entries[key] = element
	}

	b := element.Value.(*bucket)
	b.tokens = math.Min(burst, b.tokens+now.Sub(b.lastSeen).Seconds()/refillInterval)
	b.lastSeen = now

	if b.tokens < 1 {
		return false, time.Duration((1 - b.tokens) * refillInterval * float64(time.Second))
	}
	b.tokens--
	return true, 0
}

// evictIdle drops buckets that have been idle for a whole window. They are full
// again by then, so forgetting them does not loosen the limit.
func (l *RateLimiter) evictIdle(now time.Time) {
	for oldest := l.recency.Back(); oldest != nil; oldest = l.recency.Back() {
		if now.Sub(oldest.Value.(*bucket).lastSeen) < l.limit.Window {
			return
		}
		l.remove(oldest)
	}
}

func (l *RateLimiter) remove(element *list.Element) {
	delete(l.entries, element.Value.(*bucket).key)
	l.recency.Remove(element)
}

// LimitByClientIP answers with a 429 error page once a client IP exceeds the limit.
func LimitByClientIP(limiter *RateLimiter, renderer templates.Renderer) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			clientIP := auth.GetClientIP(r)
			allowed, retryAfter := limiter.Allow(clientIPKey(clientIP))
			if allowed {
				next.ServeHTTP(w, r)
				return
			}

			logging.AddMany(r.Context(), map[string]any{
				"rate_limit.blocked_by": "client_ip",
				"rate_limit.client_ip":  clientIP,
			})
			w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(retryAfter.Seconds()))))
			renderer.RenderError(w, r, http.StatusTooManyRequests, tooManyRequestsMessage(r.Context(), retryAfter))
		})
	}
}

// LimitByEmail hands requests over the limit for the submitted email address to
// limited instead of next. It applies whether or not an account exists.
func LimitByEmail(limiter *RateLimiter, limited http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if allowed, _ := limiter.Allow(emailKey(r.FormValue("email"))); allowed {
				next.ServeHTTP(w, r)
				return
			}

			logging.Add(r.Context(), "rate_limit.blocked_by", "email")
			limited.ServeHTTP(w, r)
		})
	}
}

// clientIPKey groups IPv6 addresses by /64, because a single client usually
// controls a whole /64 and could otherwise rotate through it.
func clientIPKey(clientIP string) string {
	addr, err := netip.ParseAddr(clientIP)
	if err != nil || addr.Unmap().Is4() {
		return clientIP
	}
	return netip.PrefixFrom(addr.WithZone(""), 64).Masked().String()
}

// emailKey hashes the address so that oversized input cannot inflate the limiter's memory.
func emailKey(email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	return string(sum[:])
}

func tooManyRequestsMessage(ctx context.Context, retryAfter time.Duration) string {
	minutes := int(math.Ceil(retryAfter.Minutes()))
	if minutes <= 1 {
		return i18n.T(ctx, "Too many attempts. Please try again in a minute.")
	}
	return i18n.T(ctx, "Too many attempts. Please try again in %d minutes.", minutes)
}
