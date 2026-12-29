package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/config"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/middleware"
	"github.com/mr-flannery/go-recipe-book/src/templates"
)

func TestForgotPassword_RespondsIdenticallyWhenEmailIsRateLimited(t *testing.T) {
	const email = "user@example.com"

	for name, userExists := range map[string]bool{"existing account": true, "unknown account": false} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				tokensCreated := 0
				h := &Handler{
					Renderer: templates.NewRenderer(templates.Templates),
					Accounts: newAccountService(&fakes.AccountRepository{
						GetUserByEmailFunc: func(ctx context.Context, email string) (accounts.User, error) {
							if !userExists {
								return accounts.User{}, domain.ErrNotFound
							}
							return accounts.User{ID: 1, IsActive: true, Username: "user", Email: email, PasswordHash: ""}, nil
						},
						InsertResetTokenFunc: func(ctx context.Context, token accounts.PasswordResetToken) error {
							tokensCreated++
							return nil
						},
					}),
				}
				limiter := middleware.NewRateLimiter(config.RateLimit{Requests: 1, Window: time.Hour})
				handler := middleware.LimitByEmail(limiter, http.HandlerFunc(h.ForgotPasswordSentHandler))(
					http.HandlerFunc(h.PostForgotPasswordHandler))

				submit := func() *httptest.ResponseRecorder {
					body := strings.NewReader(url.Values{"email": {email}}.Encode())
					req := httptest.NewRequest(http.MethodPost, "/forgot-password", body)
					req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
					rec := httptest.NewRecorder()
					handler.ServeHTTP(rec, req)
					return rec
				}

				normal, limited := submit(), submit()
				synctest.Wait()

				if !strings.Contains(normal.Body.String(), "If an account exists with that email") {
					t.Error("expected the normal success message")
				}
				if normal.Code != limited.Code || normal.Body.String() != limited.Body.String() {
					t.Error("expected limited response to equal the normal response")
				}
				if len(limited.Header()) != len(normal.Header()) {
					t.Errorf("expected equal headers, got %v and %v", normal.Header(), limited.Header())
				}
				if userExists && tokensCreated != 1 {
					t.Errorf("expected one reset token, got %d", tokensCreated)
				}
			})
		})
	}
}
