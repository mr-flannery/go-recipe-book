package accounts

import (
	"context"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

// Repository stores users and what belongs to them. Methods that look up a single item, and
// those that change or delete one, return domain.ErrNotFound if it doesn't exist.
type Repository interface {
	// Atomically undoes all changes made through tx if run returns an error.
	Atomically(ctx context.Context, run func(tx Repository) error) error

	GetUser(ctx context.Context, id int) (User, error)
	GetUserByEmail(ctx context.Context, email string) (User, error)
	GetUserByUsername(ctx context.Context, username string) (User, error)
	// ListUsers returns all users by name.
	ListUsers(ctx context.Context) ([]User, error)
	InsertUser(ctx context.Context, user User) error
	SetPasswordHash(ctx context.Context, userID int, passwordHash string) error
	SetLanguage(ctx context.Context, userID int, language domain.Language) error
	SetLastLogin(ctx context.Context, userID int, at time.Time) error
	// OrphanContent leaves the user's recipes and comments without an author.
	OrphanContent(ctx context.Context, userID int) error
	// DeleteUser also deletes the user's sessions, API keys, preferences, personal tags,
	// reset tokens, extraction jobs and proposals. It fails if the user still has recipes or comments.
	DeleteUser(ctx context.Context, id int) error

	InsertSession(ctx context.Context, session Session) error
	GetSession(ctx context.Context, id string) (Session, error)
	SetSessionExpiry(ctx context.Context, id string, expiresAt time.Time) error
	// DeleteSession does nothing if the session doesn't exist.
	DeleteSession(ctx context.Context, id string) error
	DeleteSessionsOfUser(ctx context.Context, userID int) error
	// DeleteExpiredSessions deletes all sessions for which IsExpired is true.
	DeleteExpiredSessions(ctx context.Context, now time.Time) (int, error)

	// InsertRegistration returns ErrUserExists if there is a user with the same name or email,
	// and ErrRegistrationPending if there is a pending request with one of them.
	InsertRegistration(ctx context.Context, request RegistrationRequest) error
	// GetRegistrationForReview locks the request until the end of the transaction, so that no
	// two admins review it.
	GetRegistrationForReview(ctx context.Context, id int) (RegistrationRequest, error)
	// SaveReview stores the status and the reviewer.
	SaveReview(ctx context.Context, request RegistrationRequest) error
	// ListRegistrations returns the newest requests first.
	ListRegistrations(ctx context.Context, limit, offset int) ([]RegistrationRequest, error)
	CountRegistrations(ctx context.Context) (int, error)

	InsertResetToken(ctx context.Context, token PasswordResetToken) error
	GetResetToken(ctx context.Context, tokenHash string) (PasswordResetToken, error)
	// ClaimValidResetToken marks the token as used and returns its user, or domain.ErrNotFound
	// if there is no token for which IsValid is true. It is one statement, so that only one of
	// several concurrent requests can use the token.
	ClaimValidResetToken(ctx context.Context, tokenHash string, now time.Time) (int, error)
	// DeleteInvalidResetTokens deletes all tokens for which IsValid is false.
	DeleteInvalidResetTokens(ctx context.Context, now time.Time) (int, error)

	InsertAPIKey(ctx context.Context, key APIKey) error
	GetAPIKeyByHash(ctx context.Context, keyHash string) (APIKey, error)
	// ListAPIKeys returns the newest keys first.
	ListAPIKeys(ctx context.Context, userID int) ([]APIKey, error)
	SetAPIKeyLastUsed(ctx context.Context, id int, at time.Time) error
	// DeleteAPIKey only deletes keys of the user.
	DeleteAPIKey(ctx context.Context, userID, id int) error

	// GetPreferences returns empty strings for settings that the user hasn't chosen.
	GetPreferences(ctx context.Context, userID int) (Preferences, error)
	InsertPreferencesIfMissing(ctx context.Context, preferences Preferences) error
	SetPageSize(ctx context.Context, userID, pageSize int) error
	SetViewMode(ctx context.Context, userID int, viewMode string) error
	SetTheme(ctx context.Context, userID int, theme string) error
	SetUnits(ctx context.Context, userID int, units recipes.UnitSystems) error
}

// KeyCipher encrypts API keys, so that users can look them up later.
type KeyCipher interface {
	Encrypt(plaintext string) (string, error)
	Decrypt(encrypted string) (string, error)
}

type Notifier interface {
	RegistrationRequested(ctx context.Context, admin Contact, request RegistrationRequest) error
	RegistrationApproved(ctx context.Context, request RegistrationRequest) error
	PasswordResetRequested(ctx context.Context, user User, token string) error
}

type Contact struct {
	Username string
	Email    string
	Language domain.Language
}

// RecipeData is implemented by recipes.Service.
type RecipeData interface {
	GetByAuthor(ctx context.Context, authorID int) ([]recipes.Recipe, error)
	GetEditedTranslationsByAuthor(ctx context.Context, authorID int) ([]recipes.Translation, error)
	GetCommentsByAuthor(ctx context.Context, userID int) ([]recipes.Comment, error)
	GetAllUserTags(ctx context.Context, userID int) ([]recipes.UserTag, error)
	GetProposalsInvolving(ctx context.Context, userID int) ([]recipes.Proposal, error)
	CountProposalsToReview(ctx context.Context, actor domain.Actor) (int, error)
}
