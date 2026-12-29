package store

import (
	"context"
	"errors"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/models"
)

var (
	// ErrJobHasRecipe is returned when saving a second recipe for the same extraction job.
	ErrJobHasRecipe        = errors.New("extraction job already has a recipe")
	ErrUserExists          = errors.New("username or email already exists")
	ErrRegistrationPending = errors.New("registration request already pending for this username or email")
	// ErrInvalidResetToken also covers expired and already used tokens.
	ErrInvalidResetToken = errors.New("invalid or expired reset token")
)

// RecipeStore owns recipes and their tag assignments. The tags themselves belong to
// TagStore and must exist before they can be assigned.
type RecipeStore interface {
	// Save stores the recipe and its tag assignments together or not at all.
	// It returns ErrJobHasRecipe if recipe.ExtractionJobID already has a recipe.
	Save(ctx context.Context, recipe models.Recipe, tags []models.Tag) (int, error)
	GetByID(ctx context.Context, id string) (models.Recipe, error)
	// GetByExtractionJobID returns sql.ErrNoRows if the job has no recipe.
	GetByExtractionJobID(ctx context.Context, jobID int) (models.Recipe, error)
	// Update replaces the recipe's tag assignments, together with the recipe or not at all.
	// It keeps the stored image if recipe.Image is empty.
	Update(ctx context.Context, recipe models.Recipe, tags []models.Tag) error
	AssignTag(ctx context.Context, recipeID, tagID int) error
	UnassignTag(ctx context.Context, recipeID, tagID int) error
	Delete(ctx context.Context, id string) error
	GetAll(ctx context.Context) ([]models.Recipe, error)
	GetByAuthorID(ctx context.Context, authorID int) ([]models.Recipe, error)
	GetFiltered(ctx context.Context, params models.FilterParams) ([]models.RecipeListItem, error)
	CountFiltered(ctx context.Context, params models.FilterParams) (int, error)
	GetRandomID(ctx context.Context) (int, error)
	SearchByTitle(ctx context.Context, query string, limit int) ([]models.RecipeSearchResult, error)
	// The image methods return sql.ErrNoRows if the recipe does not exist or has no image.
	GetImageUpdatedAt(ctx context.Context, recipeID int) (time.Time, error)
	GetImage(ctx context.Context, recipeID int) (models.RecipeImage, error)
	// GetThumbnail returns the original image if no thumbnail can be generated.
	GetThumbnail(ctx context.Context, recipeID int) (models.RecipeImage, error)
}

// TagStore owns the tags that all recipes share. RecipeStore assigns them to recipes.
type TagStore interface {
	GetOrCreate(ctx context.Context, name string) (models.Tag, error)
	Search(ctx context.Context, query string) ([]models.Tag, error)
	GetByRecipeID(ctx context.Context, recipeID int) ([]models.Tag, error)
	GetForRecipes(ctx context.Context, recipeIDs []int) (map[int][]models.Tag, error)
}

type UserTagStore interface {
	GetOrCreate(ctx context.Context, userID, recipeID int, name string) (models.UserTag, error)
	Search(ctx context.Context, userID int, query string) ([]string, error)
	GetByRecipeID(ctx context.Context, userID, recipeID int) ([]models.UserTag, error)
	GetByUserID(ctx context.Context, userID int) ([]models.UserTag, error)
	GetForRecipes(ctx context.Context, userID int, recipeIDs []int) (map[int][]models.UserTag, error)
	Remove(ctx context.Context, userID, tagID int) error
}

type CommentStore interface {
	GetByRecipeID(ctx context.Context, recipeID string) ([]models.Comment, error)
	GetByID(ctx context.Context, commentID int) (models.Comment, error)
	GetByUserID(ctx context.Context, userID int) ([]models.Comment, error)
	Save(ctx context.Context, comment models.Comment) error
	Update(ctx context.Context, commentID int, content string) error
	Delete(ctx context.Context, commentID int) error
	GetLatestByUserAndRecipe(ctx context.Context, userID, recipeID int) (models.Comment, error)
}

type IngredientStore interface {
	Search(ctx context.Context, query string, limit int) ([]string, error)
	GetOrCreate(ctx context.Context, name string) (int, error)
}

type AuthUser struct {
	ID       int
	Username string
	Email    string
	IsAdmin  bool
	IsActive bool
}

type Session struct {
	ID        string
	UserID    int
	IPAddress string
	UserAgent string
}

type RegistrationRequest struct {
	ID           int
	Username     string
	Email        string
	PasswordHash string
	RequestedAt  time.Time
	Status       string
}

type FullAuthUser struct {
	ID        int
	Username  string
	Email     string
	IsAdmin   bool
	IsActive  bool
	CreatedAt time.Time
	LastLogin *time.Time
}

type AuthStore interface {
	GetUserByEmail(ctx context.Context, email string) (*AuthUser, string, error)
	UpdateLastLogin(ctx context.Context, userID int) error
	GetUserByID(ctx context.Context, userID int) (*AuthUser, error)
	GetFullUserByID(ctx context.Context, userID int) (*FullAuthUser, error)
	GetUserIDByUsername(ctx context.Context, username string) (int, error)

	CreateSession(ctx context.Context, session *Session) error
	GetSession(ctx context.Context, sessionID string) (*Session, error)
	DeleteSession(ctx context.Context, sessionID string) error
	DeleteExpiredSessions(ctx context.Context) (int64, error)
	DeleteUserSessions(ctx context.Context, userID int) error
	GetActiveSessionCount(ctx context.Context, userID int) (int, error)
	ExtendSession(ctx context.Context, sessionID string) error

	CreateRegistrationRequest(ctx context.Context, username, email, passwordHash string) error
	GetPendingRegistrations(ctx context.Context) ([]RegistrationRequest, error)
	GetAllRegistrations(ctx context.Context) ([]RegistrationRequest, error)
	GetAllRegistrationsPaginated(ctx context.Context, limit, offset int) ([]RegistrationRequest, error)
	CountAllRegistrations(ctx context.Context) (int, error)
	ApproveRegistration(ctx context.Context, requestID, adminID int) error
	RejectRegistration(ctx context.Context, requestID, adminID int) error

	CreateUser(ctx context.Context, username, email, passwordHash string, isAdmin bool) error
	UserExists(ctx context.Context, username string) (bool, error)

	GetAllUsers(ctx context.Context) ([]AuthUser, error)
	DeleteUser(ctx context.Context, userID int) error

	CreatePasswordResetToken(ctx context.Context, userID int, tokenHash string, expiresAt time.Time) error
	GetPasswordResetToken(ctx context.Context, tokenHash string) (*PasswordResetToken, error)
	MarkPasswordResetTokenUsed(ctx context.Context, tokenHash string) error
	DeleteExpiredPasswordResetTokens(ctx context.Context) (int64, error)
	UpdateUserPassword(ctx context.Context, userID int, passwordHash string) error
	ResetPasswordWithToken(ctx context.Context, tokenHash string, newPasswordHash string) (int, error)
}

type UserPreferencesStore interface {
	Get(ctx context.Context, userID int) (*models.UserPreferences, error)
	SetPageSize(ctx context.Context, userID, pageSize int) error
	SetViewMode(ctx context.Context, userID int, viewMode string) error
	SetTheme(ctx context.Context, userID int, theme string) error
}

type PasswordResetToken struct {
	ID        int
	UserID    int
	ExpiresAt time.Time
	UsedAt    *time.Time
}

type APIKey struct {
	ID           int
	UserID       int
	Name         string
	KeyPrefix    string
	EncryptedKey string
	CreatedAt    time.Time
	LastUsedAt   *time.Time
}

type APIKeyStore interface {
	Create(ctx context.Context, userID int, name string, keyHash string, keyPrefix string, encryptedKey string) (int, error)
	GetByKeyHash(ctx context.Context, keyHash string) (*APIKey, error)
	GetByUserID(ctx context.Context, userID int) ([]APIKey, error)
	Delete(ctx context.Context, userID int, keyID int) error
	UpdateLastUsed(ctx context.Context, keyID int) error
}

type ExtractionJob struct {
	ID           int
	UserID       int
	Username     string
	JobType      string
	InputURL     *string
	Status       string
	ErrorMessage *string
	// The recipe is not populated by ClaimPendingJob. It is missing if it was deleted.
	RecipeID     *int
	RecipeTitle  *string
	AttemptCount int
	CreatedAt    time.Time
	UpdatedAt    time.Time
	CompletedAt  *time.Time
	RetryAfter   *time.Time
	// Only populated by ClaimPendingJob, because the first three can be large.
	InputData         []byte
	LLMInput          *string
	LLMOutput         *string
	FailureNotifiedAt *time.Time
}

// Running jobs update their heartbeat every minute, so a job that has been silent
// for this long was interrupted, e.g. by a deploy.
const StaleJobThreshold = 5 * time.Minute

func (j ExtractionJob) IsStuck() bool {
	return j.Status == "processing" && time.Since(j.UpdatedAt) > StaleJobThreshold
}

func (j ExtractionJob) IsWaitingForRetry() bool {
	return j.Status == "pending" && j.RetryAfter != nil && j.RetryAfter.After(time.Now())
}

type ExtractionFeedback struct {
	ID           int
	JobID        int
	UserID       int
	Username     string
	Rating       int
	FeedbackType string
	Comment      *string
	CreatedAt    time.Time
}

type ExtractionJobStore interface {
	Create(ctx context.Context, userID int, jobType string, inputURL *string, inputData []byte) (int, error)
	GetByID(ctx context.Context, id int) (*ExtractionJob, error)
	GetByUserID(ctx context.Context, userID int, limit, offset int) ([]ExtractionJob, error)
	CountByUserID(ctx context.Context, userID int) (int, error)
	GetAll(ctx context.Context, limit, offset int) ([]ExtractionJob, error)
	CountAll(ctx context.Context) (int, error)
	ClaimPendingJob(ctx context.Context) (*ExtractionJob, error)
	UpdateStatus(ctx context.Context, id int, status string, errorMessage *string) error
	UpdateLLMData(ctx context.Context, id int, llmInput, llmOutput string) error
	MarkCompleted(ctx context.Context, id int) error
	IncrementAttemptCount(ctx context.Context, id int) error
	// ResetForRetry is for the worker that is running the job. It doesn't check the job's state.
	ResetForRetry(ctx context.Context, id int) error
	// ResetIfRetryable only resets jobs that have failed, are stuck or are waiting for a retry.
	// It returns false for other jobs.
	ResetIfRetryable(ctx context.Context, id int) (bool, error)
	ScheduleRetry(ctx context.Context, id int, retryAfter time.Time, errorMessage string) error
	MarkFailed(ctx context.Context, id int, errorMessage string, permanent bool) error
	RequeueFailed(ctx context.Context) (int, error)
	Heartbeat(ctx context.Context, id int) error
	RequeueStale(ctx context.Context) (int, error)
	MarkFailureNotified(ctx context.Context, id int) error
}

type ExtractionFeedbackStore interface {
	Create(ctx context.Context, jobID, userID int, rating int, feedbackType string, comment *string) error
	GetByJobID(ctx context.Context, jobID int) (*ExtractionFeedback, error)
	GetAll(ctx context.Context, limit, offset int) ([]ExtractionFeedback, error)
	CountAll(ctx context.Context) (int, error)
}
