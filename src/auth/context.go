package auth

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/i18n"
	"github.com/mr-flannery/go-recipe-book/src/logging"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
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
	Units      recipes.UnitSystems
	// Language is empty for visitors and users who haven't chosen one. Use i18n.FromContext for
	// the language of a request.
	Language domain.Language
	// countProposals is nil for visitors.
	countProposals func() int
}

// ProposalsToReview counts the open proposals that are waiting for the user. It is only loaded when
// a page shows it, because images and htmx fragments don't.
func (u *UserInfo) ProposalsToReview() int {
	if u.countProposals == nil {
		return 0
	}
	return u.countProposals()
}

// UserContextMiddleware also keeps sessions alive that are in use. If a session can't be checked,
// it calls showError, because the user would appear to be logged out otherwise.
func UserContextMiddleware(service *accounts.Service, cookie SessionCookie, showError func(w http.ResponseWriter, r *http.Request, statusCode int, message string)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := r.Context()
			userInfo, err := loadUserInfo(w, r, service, cookie)
			if err != nil {
				logging.AddError(ctx, err, "Failed to load session")
				showError(w, r, http.StatusInternalServerError, i18n.T(ctx, FailureMessage))
				return
			}
			ctx = ContextWithUserInfo(ctx, userInfo)
			if userInfo.Language != "" {
				ctx = i18n.WithLanguage(ctx, userInfo.Language)
			}

			if userInfo.IsLoggedIn {
				trace.SpanFromContext(ctx).SetAttributes(
					attribute.Int("user.id", userInfo.UserID),
					attribute.String("user.username", userInfo.Username),
					attribute.Bool("user.is_admin", userInfo.IsAdmin),
				)
				logging.AddMany(ctx, map[string]any{
					"user.id":       userInfo.UserID,
					"user.username": userInfo.Username,
					"user.is_admin": userInfo.IsAdmin,
				})
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func anonymousUserInfo() *UserInfo {
	return &UserInfo{Theme: accounts.DefaultTheme}
}

func loadUserInfo(w http.ResponseWriter, r *http.Request, service *accounts.Service, cookie SessionCookie) (*UserInfo, error) {
	ctx := r.Context()
	sessionID, err := cookie.SessionID(r)
	if err != nil {
		return anonymousUserInfo(), nil
	}
	use, err := service.UseSession(ctx, sessionID)
	if errors.Is(err, domain.ErrNotFound) {
		return anonymousUserInfo(), nil
	}
	if err != nil {
		return nil, err
	}
	if use.WasExtended {
		cookie.Set(w, sessionID, time.Until(use.Session.ExpiresAt))
	}
	user := use.User
	preferences, err := service.GetPreferences(ctx, user.ID)
	if err != nil {
		preferences = accounts.DefaultPreferences(user.ID)
	}
	return &UserInfo{
		IsLoggedIn: true,
		IsAdmin:    user.IsAdmin,
		Username:   user.Username,
		UserID:     user.ID,
		Theme:      preferences.Theme,
		PageSize:   preferences.PageSize,
		ViewMode:   preferences.ViewMode,
		Units:      preferences.Units,
		Language:   user.Language,
		countProposals: func() int {
			count, err := service.Recipes.CountProposalsToReview(ctx, domain.Actor{UserID: user.ID, IsAdmin: user.IsAdmin})
			if err != nil {
				logging.AddError(ctx, err, "Failed to count proposals")
			}
			return count
		},
	}, nil
}

func GetUserInfoFromContext(ctx context.Context) *UserInfo {
	userInfo, ok := ctx.Value(userInfoKey).(*UserInfo)
	if !ok {
		return anonymousUserInfo()
	}
	return userInfo
}

func GetUserFromContext(ctx context.Context) *accounts.User {
	userInfo := GetUserInfoFromContext(ctx)
	if !userInfo.IsLoggedIn {
		return nil
	}
	return &accounts.User{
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

// ActorFromContext returns the user for whom the request is made, as services expect it.
func ActorFromContext(ctx context.Context) domain.Actor {
	userInfo := GetUserInfoFromContext(ctx)
	if !userInfo.IsLoggedIn {
		return domain.Actor{}
	}
	return domain.Actor{UserID: userInfo.UserID, IsAdmin: userInfo.IsAdmin}
}
