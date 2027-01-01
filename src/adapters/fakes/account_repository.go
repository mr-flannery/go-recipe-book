package fakes

import (
	"context"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

// AccountRepository implements accounts.Repository. Methods without a function return
// zero values, or domain.ErrNotFound if they look up a single item.
type AccountRepository struct {
	GetUserFunc                    func(ctx context.Context, id int) (accounts.User, error)
	GetUserByEmailFunc             func(ctx context.Context, email string) (accounts.User, error)
	GetUserByUsernameFunc          func(ctx context.Context, username string) (accounts.User, error)
	ListUsersFunc                  func(ctx context.Context) ([]accounts.User, error)
	InsertUserFunc                 func(ctx context.Context, user accounts.User) error
	SetPasswordHashFunc            func(ctx context.Context, userID int, passwordHash string) error
	SetLanguageFunc                func(ctx context.Context, userID int, language domain.Language) error
	SetLastLoginFunc               func(ctx context.Context, userID int, at time.Time) error
	OrphanContentFunc              func(ctx context.Context, userID int) error
	DeleteUserFunc                 func(ctx context.Context, id int) error
	InsertSessionFunc              func(ctx context.Context, session accounts.Session) error
	GetSessionFunc                 func(ctx context.Context, id string) (accounts.Session, error)
	SetSessionExpiryFunc           func(ctx context.Context, id string, expiresAt time.Time) error
	DeleteSessionFunc              func(ctx context.Context, id string) error
	DeleteSessionsOfUserFunc       func(ctx context.Context, userID int) error
	DeleteExpiredSessionsFunc      func(ctx context.Context, now time.Time) (int, error)
	InsertRegistrationFunc         func(ctx context.Context, request accounts.RegistrationRequest) error
	GetRegistrationForReviewFunc   func(ctx context.Context, id int) (accounts.RegistrationRequest, error)
	SaveReviewFunc                 func(ctx context.Context, request accounts.RegistrationRequest) error
	ListRegistrationsFunc          func(ctx context.Context, limit, offset int) ([]accounts.RegistrationRequest, error)
	CountRegistrationsFunc         func(ctx context.Context) (int, error)
	InsertResetTokenFunc           func(ctx context.Context, token accounts.PasswordResetToken) error
	GetResetTokenFunc              func(ctx context.Context, tokenHash string) (accounts.PasswordResetToken, error)
	ClaimValidResetTokenFunc       func(ctx context.Context, tokenHash string, now time.Time) (int, error)
	DeleteInvalidResetTokensFunc   func(ctx context.Context, now time.Time) (int, error)
	InsertAPIKeyFunc               func(ctx context.Context, key accounts.APIKey) error
	GetAPIKeyByHashFunc            func(ctx context.Context, keyHash string) (accounts.APIKey, error)
	ListAPIKeysFunc                func(ctx context.Context, userID int) ([]accounts.APIKey, error)
	SetAPIKeyLastUsedFunc          func(ctx context.Context, id int, at time.Time) error
	DeleteAPIKeyFunc               func(ctx context.Context, userID, id int) error
	GetPreferencesFunc             func(ctx context.Context, userID int) (accounts.Preferences, error)
	InsertPreferencesIfMissingFunc func(ctx context.Context, preferences accounts.Preferences) error
	SetPageSizeFunc                func(ctx context.Context, userID, pageSize int) error
	SetViewModeFunc                func(ctx context.Context, userID int, viewMode string) error
	SetThemeFunc                   func(ctx context.Context, userID int, theme string) error
	SetUnitsFunc                   func(ctx context.Context, userID int, units recipes.UnitSystems) error
}

// Atomically can't undo anything, so tests of rollbacks need a database.
func (f *AccountRepository) Atomically(ctx context.Context, run func(tx accounts.Repository) error) error {
	return run(f)
}

func (f *AccountRepository) GetUser(ctx context.Context, id int) (accounts.User, error) {
	if f.GetUserFunc != nil {
		return f.GetUserFunc(ctx, id)
	}
	return accounts.User{}, domain.ErrNotFound
}

func (f *AccountRepository) GetUserByEmail(ctx context.Context, email string) (accounts.User, error) {
	if f.GetUserByEmailFunc != nil {
		return f.GetUserByEmailFunc(ctx, email)
	}
	return accounts.User{}, domain.ErrNotFound
}

func (f *AccountRepository) GetUserByUsername(ctx context.Context, username string) (accounts.User, error) {
	if f.GetUserByUsernameFunc != nil {
		return f.GetUserByUsernameFunc(ctx, username)
	}
	return accounts.User{}, domain.ErrNotFound
}

func (f *AccountRepository) ListUsers(ctx context.Context) ([]accounts.User, error) {
	if f.ListUsersFunc != nil {
		return f.ListUsersFunc(ctx)
	}
	return nil, nil
}

func (f *AccountRepository) InsertUser(ctx context.Context, user accounts.User) error {
	if f.InsertUserFunc != nil {
		return f.InsertUserFunc(ctx, user)
	}
	return nil
}

func (f *AccountRepository) SetPasswordHash(ctx context.Context, userID int, passwordHash string) error {
	if f.SetPasswordHashFunc != nil {
		return f.SetPasswordHashFunc(ctx, userID, passwordHash)
	}
	return nil
}

func (f *AccountRepository) SetLanguage(ctx context.Context, userID int, language domain.Language) error {
	if f.SetLanguageFunc != nil {
		return f.SetLanguageFunc(ctx, userID, language)
	}
	return nil
}

func (f *AccountRepository) SetLastLogin(ctx context.Context, userID int, at time.Time) error {
	if f.SetLastLoginFunc != nil {
		return f.SetLastLoginFunc(ctx, userID, at)
	}
	return nil
}

func (f *AccountRepository) OrphanContent(ctx context.Context, userID int) error {
	if f.OrphanContentFunc != nil {
		return f.OrphanContentFunc(ctx, userID)
	}
	return nil
}

func (f *AccountRepository) DeleteUser(ctx context.Context, id int) error {
	if f.DeleteUserFunc != nil {
		return f.DeleteUserFunc(ctx, id)
	}
	return nil
}

func (f *AccountRepository) InsertSession(ctx context.Context, session accounts.Session) error {
	if f.InsertSessionFunc != nil {
		return f.InsertSessionFunc(ctx, session)
	}
	return nil
}

func (f *AccountRepository) GetSession(ctx context.Context, id string) (accounts.Session, error) {
	if f.GetSessionFunc != nil {
		return f.GetSessionFunc(ctx, id)
	}
	return accounts.Session{}, domain.ErrNotFound
}

func (f *AccountRepository) SetSessionExpiry(ctx context.Context, id string, expiresAt time.Time) error {
	if f.SetSessionExpiryFunc != nil {
		return f.SetSessionExpiryFunc(ctx, id, expiresAt)
	}
	return nil
}

func (f *AccountRepository) DeleteSession(ctx context.Context, id string) error {
	if f.DeleteSessionFunc != nil {
		return f.DeleteSessionFunc(ctx, id)
	}
	return nil
}

func (f *AccountRepository) DeleteSessionsOfUser(ctx context.Context, userID int) error {
	if f.DeleteSessionsOfUserFunc != nil {
		return f.DeleteSessionsOfUserFunc(ctx, userID)
	}
	return nil
}

func (f *AccountRepository) DeleteExpiredSessions(ctx context.Context, now time.Time) (int, error) {
	if f.DeleteExpiredSessionsFunc != nil {
		return f.DeleteExpiredSessionsFunc(ctx, now)
	}
	return 0, nil
}

func (f *AccountRepository) InsertRegistration(ctx context.Context, request accounts.RegistrationRequest) error {
	if f.InsertRegistrationFunc != nil {
		return f.InsertRegistrationFunc(ctx, request)
	}
	return nil
}

func (f *AccountRepository) GetRegistrationForReview(ctx context.Context, id int) (accounts.RegistrationRequest, error) {
	if f.GetRegistrationForReviewFunc != nil {
		return f.GetRegistrationForReviewFunc(ctx, id)
	}
	return accounts.RegistrationRequest{}, domain.ErrNotFound
}

func (f *AccountRepository) SaveReview(ctx context.Context, request accounts.RegistrationRequest) error {
	if f.SaveReviewFunc != nil {
		return f.SaveReviewFunc(ctx, request)
	}
	return nil
}

func (f *AccountRepository) ListRegistrations(ctx context.Context, limit, offset int) ([]accounts.RegistrationRequest, error) {
	if f.ListRegistrationsFunc != nil {
		return f.ListRegistrationsFunc(ctx, limit, offset)
	}
	return nil, nil
}

func (f *AccountRepository) CountRegistrations(ctx context.Context) (int, error) {
	if f.CountRegistrationsFunc != nil {
		return f.CountRegistrationsFunc(ctx)
	}
	return 0, nil
}

func (f *AccountRepository) InsertResetToken(ctx context.Context, token accounts.PasswordResetToken) error {
	if f.InsertResetTokenFunc != nil {
		return f.InsertResetTokenFunc(ctx, token)
	}
	return nil
}

func (f *AccountRepository) GetResetToken(ctx context.Context, tokenHash string) (accounts.PasswordResetToken, error) {
	if f.GetResetTokenFunc != nil {
		return f.GetResetTokenFunc(ctx, tokenHash)
	}
	return accounts.PasswordResetToken{}, domain.ErrNotFound
}

func (f *AccountRepository) ClaimValidResetToken(ctx context.Context, tokenHash string, now time.Time) (int, error) {
	if f.ClaimValidResetTokenFunc != nil {
		return f.ClaimValidResetTokenFunc(ctx, tokenHash, now)
	}
	return 0, domain.ErrNotFound
}

func (f *AccountRepository) DeleteInvalidResetTokens(ctx context.Context, now time.Time) (int, error) {
	if f.DeleteInvalidResetTokensFunc != nil {
		return f.DeleteInvalidResetTokensFunc(ctx, now)
	}
	return 0, nil
}

func (f *AccountRepository) InsertAPIKey(ctx context.Context, key accounts.APIKey) error {
	if f.InsertAPIKeyFunc != nil {
		return f.InsertAPIKeyFunc(ctx, key)
	}
	return nil
}

func (f *AccountRepository) GetAPIKeyByHash(ctx context.Context, keyHash string) (accounts.APIKey, error) {
	if f.GetAPIKeyByHashFunc != nil {
		return f.GetAPIKeyByHashFunc(ctx, keyHash)
	}
	return accounts.APIKey{}, domain.ErrNotFound
}

func (f *AccountRepository) ListAPIKeys(ctx context.Context, userID int) ([]accounts.APIKey, error) {
	if f.ListAPIKeysFunc != nil {
		return f.ListAPIKeysFunc(ctx, userID)
	}
	return nil, nil
}

func (f *AccountRepository) SetAPIKeyLastUsed(ctx context.Context, id int, at time.Time) error {
	if f.SetAPIKeyLastUsedFunc != nil {
		return f.SetAPIKeyLastUsedFunc(ctx, id, at)
	}
	return nil
}

func (f *AccountRepository) DeleteAPIKey(ctx context.Context, userID, id int) error {
	if f.DeleteAPIKeyFunc != nil {
		return f.DeleteAPIKeyFunc(ctx, userID, id)
	}
	return nil
}

func (f *AccountRepository) GetPreferences(ctx context.Context, userID int) (accounts.Preferences, error) {
	if f.GetPreferencesFunc != nil {
		return f.GetPreferencesFunc(ctx, userID)
	}
	return accounts.Preferences{}, domain.ErrNotFound
}

func (f *AccountRepository) InsertPreferencesIfMissing(ctx context.Context, preferences accounts.Preferences) error {
	if f.InsertPreferencesIfMissingFunc != nil {
		return f.InsertPreferencesIfMissingFunc(ctx, preferences)
	}
	return nil
}

func (f *AccountRepository) SetPageSize(ctx context.Context, userID, pageSize int) error {
	if f.SetPageSizeFunc != nil {
		return f.SetPageSizeFunc(ctx, userID, pageSize)
	}
	return nil
}

func (f *AccountRepository) SetViewMode(ctx context.Context, userID int, viewMode string) error {
	if f.SetViewModeFunc != nil {
		return f.SetViewModeFunc(ctx, userID, viewMode)
	}
	return nil
}

func (f *AccountRepository) SetTheme(ctx context.Context, userID int, theme string) error {
	if f.SetThemeFunc != nil {
		return f.SetThemeFunc(ctx, userID, theme)
	}
	return nil
}

func (f *AccountRepository) SetUnits(ctx context.Context, userID int, units recipes.UnitSystems) error {
	if f.SetUnitsFunc != nil {
		return f.SetUnitsFunc(ctx, userID, units)
	}
	return nil
}
