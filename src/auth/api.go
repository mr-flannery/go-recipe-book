package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/logging"
)

func RequireAPIKey(service *accounts.Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				logging.AddError(ctx, errors.New("missing authorization header"), "API authentication failed")
				http.Error(w, "Authorization header required", http.StatusUnauthorized)
				return
			}

			if !strings.HasPrefix(authHeader, "Bearer ") {
				logging.AddError(ctx, errors.New("invalid authorization header format"), "API authentication failed")
				http.Error(w, "Authorization header must be in Bearer token format", http.StatusUnauthorized)
				return
			}

			token := strings.TrimPrefix(authHeader, "Bearer ")
			if token == "" {
				logging.AddError(ctx, errors.New("empty bearer token"), "API authentication failed")
				http.Error(w, "Bearer token cannot be empty", http.StatusUnauthorized)
				return
			}

			apiKey, user, err := service.AuthenticateAPIKey(ctx, token)
			if errors.Is(err, domain.ErrNotFound) {
				logging.AddError(ctx, err, "API authentication failed")
				http.Error(w, "Invalid API key", http.StatusUnauthorized)
				return
			}
			if err != nil {
				logging.AddError(ctx, err, "Failed to check API key")
				http.Error(w, FailureMessage, http.StatusInternalServerError)
				return
			}

			go func() {
				_ = service.RecordAPIKeyUse(context.Background(), apiKey)
			}()

			userInfo := &UserInfo{
				IsLoggedIn: true,
				IsAdmin:    user.IsAdmin,
				Username:   user.Username,
				UserID:     user.ID,
			}
			ctx = ContextWithUserInfo(ctx, userInfo)

			logging.AddMany(ctx, map[string]any{
				"api_key.id":    apiKey.ID,
				"api_key.name":  apiKey.Name,
				"user.id":       user.ID,
				"user.username": user.Username,
			})

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
