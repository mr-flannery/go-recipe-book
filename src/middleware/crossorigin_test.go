package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	tmocks "github.com/mr-flannery/go-recipe-book/src/templates/mocks"
)

func TestBlockCrossOrigin_OnlyRejectsStateChangingRequestsFromOtherSites(t *testing.T) {
	renderer := &tmocks.MockRenderer{
		RenderErrorFunc: func(w http.ResponseWriter, r *http.Request, statusCode int, message string) {
			w.WriteHeader(statusCode)
		},
	}
	handler := BlockCrossOrigin(renderer)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	tests := []struct {
		name   string
		method string
		header string
		value  string
		want   int
	}{
		{"cross-site post", http.MethodPost, "Sec-Fetch-Site", "cross-site", http.StatusForbidden},
		{"post with foreign origin", http.MethodPost, "Origin", "https://evil.example", http.StatusForbidden},
		{"same-origin post", http.MethodPost, "Sec-Fetch-Site", "same-origin", http.StatusOK},
		{"post with own origin", http.MethodPost, "Origin", "http://example.com", http.StatusOK},
		{"post without browser headers", http.MethodPost, "", "", http.StatusOK},
		{"cross-site link", http.MethodGet, "Sec-Fetch-Site", "cross-site", http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "http://example.com/recipes/create", nil)
			if tt.header != "" {
				req.Header.Set(tt.header, tt.value)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Errorf("expected status %d, got %d", tt.want, rec.Code)
			}
		})
	}
}
