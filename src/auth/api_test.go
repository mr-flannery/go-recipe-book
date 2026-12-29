package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/domain"
)

func TestRequireAPIKey_RejectsRequestsWithoutValidKey(t *testing.T) {
	tests := map[string]struct{ header, wantMessage string }{
		"no header":   {"", "Authorization header required"},
		"basic auth":  {"Basic abc", "Authorization header must be in Bearer token format"},
		"empty token": {"Bearer ", "Bearer token cannot be empty"},
		"unknown key": {"Bearer rb_unknown", "Invalid API key"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			handler := RequireAPIKey(newService(&fakes.AccountRepository{}))(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				t.Error("expected the request to be rejected")
			}))
			req := httptest.NewRequest(http.MethodPost, "/api/recipe/upload", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusUnauthorized || strings.TrimSpace(rec.Body.String()) != tt.wantMessage {
				t.Errorf("expected 401 with %q, got %d with %q", tt.wantMessage, rec.Code, rec.Body)
			}
		})
	}
}

func TestRequireAPIKey_ReturnsServerErrorWhenKeyCanNotBeChecked(t *testing.T) {
	service := newService(&fakes.AccountRepository{
		GetAPIKeyByHashFunc: func(ctx context.Context, keyHash string) (accounts.APIKey, error) {
			return accounts.APIKey{}, errors.New("database error")
		},
	})
	handler := RequireAPIKey(service)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("expected the request to be rejected")
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/recipe/upload", nil)
	req.Header.Set("Authorization", "Bearer rb_valid")
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError || strings.TrimSpace(rec.Body.String()) != FailureMessage {
		t.Errorf("expected 500 with %q, got %d with %q", FailureMessage, rec.Code, rec.Body)
	}
}

func TestRequireAPIKey_ActsAsOwnerOfValidKey(t *testing.T) {
	usedKeys := make(chan int, 1)
	service := newService(&fakes.AccountRepository{
		GetAPIKeyByHashFunc: func(ctx context.Context, keyHash string) (accounts.APIKey, error) {
			return accounts.APIKey{ID: 7, UserID: 3, Name: "script"}, nil
		},
		GetUserFunc: func(ctx context.Context, id int) (accounts.User, error) {
			return accounts.User{ID: id, Username: "owner", IsActive: true}, nil
		},
		SetAPIKeyLastUsedFunc: func(ctx context.Context, id int, at time.Time) error {
			usedKeys <- id
			return nil
		},
	})
	var actor domain.Actor
	handler := RequireAPIKey(service)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		actor = ActorFromContext(r.Context())
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/recipe/upload", nil)
	req.Header.Set("Authorization", "Bearer rb_valid")

	handler.ServeHTTP(httptest.NewRecorder(), req)

	if want := (domain.Actor{UserID: 3}); actor != want {
		t.Errorf("expected actor %+v, got %+v", want, actor)
	}
	select {
	case id := <-usedKeys:
		if id != 7 {
			t.Errorf("expected the use of key 7 to be recorded, got %d", id)
		}
	case <-time.After(5 * time.Second):
		t.Error("expected the use of the key to be recorded")
	}
}
