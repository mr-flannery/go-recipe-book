package auth

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/mr-flannery/go-recipe-book/src/logging"
	"github.com/mr-flannery/go-recipe-book/src/models"
	"github.com/mr-flannery/go-recipe-book/src/store"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

type contextKey string

const userInfoKey contextKey = "userInfo"

type UserInfo struct {
	IsLoggedIn bool
	IsAdmin    bool
	Username   string
	UserID     int
	Theme      string
	PageSize   int
	ViewMode   string
}

func UserContextMiddleware(authStore store.AuthStore, prefsStore store.UserPreferencesStore) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			user, err := GetUserBySession(ctx, authStore, r)
			if err != nil {
				userInfo := &UserInfo{
					IsLoggedIn: false,
					IsAdmin:    false,
					Username:   "",
					UserID:     0,
					Theme:      models.DefaultTheme,
				}
				ctx = context.WithValue(ctx, userInfoKey, userInfo)
				r = r.WithContext(ctx)
			} else {
				slog.Debug("User context middleware found valid session", "username", user.Username, "userID", user.ID)

				prefs, prefsErr := prefsStore.Get(ctx, user.ID)
				if prefsErr != nil {
					prefs = &models.UserPreferences{}
				}
				theme := prefs.Theme
				if theme == "" {
					theme = models.DefaultTheme
				}

				userInfo := &UserInfo{
					IsLoggedIn: true,
					IsAdmin:    user.IsAdmin,
					Username:   user.Username,
					UserID:     user.ID,
					Theme:      theme,
					PageSize:   prefs.PageSize,
					ViewMode:   prefs.ViewMode,
				}
				ctx = context.WithValue(ctx, userInfoKey, userInfo)
				r = r.WithContext(ctx)

				span := trace.SpanFromContext(ctx)
				span.SetAttributes(
					attribute.Int("user.id", user.ID),
					attribute.String("user.username", user.Username),
					attribute.Bool("user.is_admin", user.IsAdmin),
				)

				logging.AddMany(ctx, map[string]any{
					"user.id":       user.ID,
					"user.username": user.Username,
					"user.is_admin": user.IsAdmin,
				})
			}
			next.ServeHTTP(w, r)
		})
	}
}

func GetUserInfoFromContext(ctx context.Context) *UserInfo {
	userInfo, ok := ctx.Value(userInfoKey).(*UserInfo)
	if !ok {
		return &UserInfo{
			IsLoggedIn: false,
			IsAdmin:    false,
			Username:   "",
			UserID:     0,
			Theme:      models.DefaultTheme,
		}
	}
	return userInfo
}

func GetUserFromContext(ctx context.Context) *User {
	userInfo := GetUserInfoFromContext(ctx)
	if !userInfo.IsLoggedIn {
		return nil
	}
	return &User{
		ID:       userInfo.UserID,
		Username: userInfo.Username,
		IsAdmin:  userInfo.IsAdmin,
	}
}

func IsUserAdmin(ctx context.Context) bool {
	userInfo := GetUserInfoFromContext(ctx)
	return userInfo.IsLoggedIn && userInfo.IsAdmin
}

func GetUsernameFromContext(ctx context.Context) string {
	userInfo := GetUserInfoFromContext(ctx)
	return userInfo.Username
}

func GetUserIDFromContext(ctx context.Context) int {
	userInfo := GetUserInfoFromContext(ctx)
	return userInfo.UserID
}

func ContextWithUserInfo(ctx context.Context, userInfo *UserInfo) context.Context {
	return context.WithValue(ctx, userInfoKey, userInfo)
}
