package recipes

import (
	"context"
	"errors"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

// ErrJobHasRecipe is returned when saving a second recipe for the same extraction job.
var ErrJobHasRecipe = errors.New("extraction job already has a recipe")

// Repository stores recipes with their images, tags and comments. Lookups of a single thing
// return domain.ErrNotFound if it does not exist.
type Repository interface {
	// Atomically applies everything that is done through tx, or nothing if run returns an error.
	Atomically(ctx context.Context, run func(tx Repository) error) error

	// InsertRecipe returns ErrJobHasRecipe if recipe.ExtractionJobID already has a recipe.
	InsertRecipe(ctx context.Context, recipe Recipe) (int, error)
	// UpdateRecipe stores the texts, numbers, Language and UpdatedAt. In a transaction, it also keeps others
	// from updating the recipe until the transaction ends.
	UpdateRecipe(ctx context.Context, recipe Recipe) error
	// DeleteRecipe fails if the recipe still has comments.
	DeleteRecipe(ctx context.Context, recipeID int) error
	GetRecipe(ctx context.Context, recipeID int) (Recipe, error)
	GetRecipeByExtractionJob(ctx context.Context, jobID int) (Recipe, error)
	GetRecipesByAuthor(ctx context.Context, authorID int) ([]Recipe, error)
	// ListRecipes returns the requested page of matching recipes, newest first.
	ListRecipes(ctx context.Context, filter Filter) ([]RecipeListItem, error)
	// CountRecipes counts the matching recipes of all pages.
	CountRecipes(ctx context.Context, filter Filter) (int, error)
	GetRandomRecipeID(ctx context.Context) (int, error)
	SearchRecipesByTitle(ctx context.Context, query string, limit int) ([]RecipeSearchResult, error)
	SearchIngredients(ctx context.Context, query string, limit int) ([]string, error)

	SetRecipeLanguage(ctx context.Context, recipeID int, language domain.Language) error
	GetTranslations(ctx context.Context, recipeID int) ([]Translation, error)
	GetEditedTranslationsByAuthor(ctx context.Context, authorID int) ([]Translation, error)
	// SaveTranslation replaces an earlier translation into the same language.
	SaveTranslation(ctx context.Context, translation Translation) error
	// DeleteTranslation does nothing if there is no such translation.
	DeleteTranslation(ctx context.Context, recipeID int, language domain.Language) error

	GetTranslationJobs(ctx context.Context, recipeID int) ([]TranslationJob, error)
	// SaveTranslationJob replaces an earlier job for the same recipe and language.
	SaveTranslationJob(ctx context.Context, job TranslationJob) error
	// ClaimTranslationJob marks the oldest job that is due as processing and counts the attempt.
	// Jobs that have been processing since before staleBefore were interrupted and are due, too.
	// It is one statement, so that no two workers get the same job.
	ClaimTranslationJob(ctx context.Context, now, staleBefore time.Time) (TranslationJob, error)
	// UpdateClaimedTranslationJob returns false without changing anything if the job was replaced
	// or deleted since it was claimed.
	UpdateClaimedTranslationJob(ctx context.Context, claimed, updated TranslationJob) (bool, error)
	// DeleteUnfinishedTranslationJob keeps completed jobs, which are only a record.
	DeleteUnfinishedTranslationJob(ctx context.Context, recipeID int, language domain.Language) error
	// ListTranslationJobs returns the latest jobs first.
	ListTranslationJobs(ctx context.Context, limit, offset int) ([]TranslationJobListItem, error)
	CountTranslationJobs(ctx context.Context) (int, error)
	InsertTranslationTry(ctx context.Context, try TranslationTry) error
	// GetTranslationTries returns the latest tries, newest first.
	GetTranslationTries(ctx context.Context, recipeID int, language domain.Language, limit int) ([]TranslationTry, error)

	// InsertProposal returns ErrAlreadyProposed if the proposal is open and the proposer has another
	// open one for the same recipe or translation.
	InsertProposal(ctx context.Context, proposal Proposal, image []byte) (int, error)
	// GetProposal returns the proposal with its ProposerName.
	GetProposal(ctx context.Context, proposalID int) (Proposal, error)
	// GetProposalImage returns domain.ErrNotFound if the proposal has no image, too.
	GetProposalImage(ctx context.Context, proposalID int) ([]byte, error)
	// CloseOpenProposal stores the Status, Answer and ClosedAt. It returns false without changing
	// anything if the stored proposal isn't open anymore. It is one statement, so that only one of
	// several concurrent decisions counts.
	CloseOpenProposal(ctx context.Context, proposal Proposal) (bool, error)
	// ListProposals returns open proposals first, and among each other the newest first.
	ListProposals(ctx context.Context, filter ProposalFilter, limit, offset int) ([]ProposalListItem, error)
	CountProposals(ctx context.Context, filter ProposalFilter) (int, error)
	// GetProposalsInvolving returns the proposals that the user has made, and those with an answer
	// for the user's recipes.
	GetProposalsInvolving(ctx context.Context, userID int) ([]Proposal, error)

	// The image lookups return domain.ErrNotFound for recipes without an image, too.
	GetImageUpdatedAt(ctx context.Context, recipeID int) (time.Time, error)
	GetImage(ctx context.Context, recipeID int) (RecipeImage, error)
	GetThumbnail(ctx context.Context, recipeID int) (Thumbnail, error)
	SetImage(ctx context.Context, recipeID int, image, thumbnail []byte, updatedAt time.Time) error
	// DeleteImage also deletes the thumbnail. It does nothing if the recipe has no image.
	DeleteImage(ctx context.Context, recipeID int) error
	// SetMissingThumbnail does nothing if the recipe already has a thumbnail, or if its image is
	// no longer the one from imageUpdatedAt.
	SetMissingThumbnail(ctx context.Context, recipeID int, thumbnail []byte, imageUpdatedAt time.Time) error

	// GetOrCreateTag must not be called in a transaction: transactions that create the same tags
	// in different orders would block each other.
	GetOrCreateTag(ctx context.Context, name string) (Tag, error)
	SearchTags(ctx context.Context, query string, limit int) ([]Tag, error)
	// GetTags returns the tags by recipe ID.
	GetTags(ctx context.Context, recipeIDs ...int) (map[int][]Tag, error)
	AssignTag(ctx context.Context, recipeID, tagID int) error
	UnassignTag(ctx context.Context, recipeID, tagID int) error
	UnassignAllTags(ctx context.Context, recipeID int) error

	GetOrCreateUserTag(ctx context.Context, userID, recipeID int, name string) (UserTag, error)
	SearchUserTags(ctx context.Context, userID int, query string, limit int) ([]string, error)
	// GetUserTags returns the user's personal tags by recipe ID.
	GetUserTags(ctx context.Context, userID int, recipeIDs ...int) (map[int][]UserTag, error)
	GetAllUserTags(ctx context.Context, userID int) ([]UserTag, error)
	// DeleteUserTag does nothing if the tag belongs to another user.
	DeleteUserTag(ctx context.Context, userID, tagID int) error

	// GetComments returns the recipe's comments with their AuthorUsername, newest first.
	GetComments(ctx context.Context, recipeID int) ([]Comment, error)
	GetComment(ctx context.Context, commentID int) (Comment, error)
	GetCommentsByAuthor(ctx context.Context, authorID int) ([]Comment, error)
	InsertComment(ctx context.Context, comment Comment) (Comment, error)
	UpdateComment(ctx context.Context, comment Comment) (Comment, error)
	DeleteComment(ctx context.Context, commentID int) error
	DeleteCommentsOnRecipe(ctx context.Context, recipeID int) error
}

type Notifier interface {
	// ProposalReceived tells the author of the recipe, or an admin if it has none.
	ProposalReceived(ctx context.Context, recipe Recipe, proposal Proposal) error
	// ProposalDecided tells the proposer that the proposal was accepted or rejected.
	ProposalDecided(ctx context.Context, recipe Recipe, proposal Proposal) error
}

type ImageProcessor interface {
	// DetectContentType returns false for data that is not a supported image.
	DetectContentType(data []byte) (string, bool)
	// WithThumbnailGenerator calls use when no other thumbnail is being generated. Loading the
	// original image in there keeps waiting requests from holding images in memory.
	WithThumbnailGenerator(ctx context.Context, use func(generate ThumbnailGenerator) error) error
}

type TranslationRequest struct {
	Texts  Texts
	Target domain.Language
	// Previous is the answer that has the Mistakes, or nil if this isn't a correction.
	Previous *Texts
	Mistakes TranslationMistakes
}

type TranslationAnswer struct {
	Texts Texts
	// Source is the language that the texts were in.
	Source domain.Language
	// Model is also set if there is an error.
	Model string
}

type Translator interface {
	Translate(ctx context.Context, request TranslationRequest) (TranslationAnswer, error)
}

type ThumbnailGenerator func(image []byte) ([]byte, error)
