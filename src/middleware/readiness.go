package middleware

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
)

type Readiness struct {
	ready atomic.Bool
}

func NewReadiness() *Readiness {
	return &Readiness{}
}

func (r *Readiness) IsReady() bool {
	return r.ready.Load()
}

func (r *Readiness) SetReady(ready bool) {
	r.ready.Store(ready)
}

// Gate returns 503 for any request other than the always-allowed paths
// (health check and static assets) until the service is marked ready.
func (r *Readiness) Gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if r.ready.Load() || isAlwaysAllowed(req.URL.Path) {
			next.ServeHTTP(w, req)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": false,
			"error":   "service starting: database not ready",
		})
	})
}

func isAlwaysAllowed(path string) bool {
	if path == "/api/health" {
		return true
	}
	return strings.HasPrefix(path, "/static/")
}
