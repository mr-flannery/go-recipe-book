package fakes

import (
	"context"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

// RecipeRepository implements recipes.Repository. Methods without a function return
// zero values, or domain.ErrNotFound for images, proposals, recipes of extraction jobs and the next translation job.
type RecipeRepository struct {
	InsertRecipeFunc                   func(ctx context.Context, recipe recipes.Recipe) (int, error)
	UpdateRecipeFunc                   func(ctx context.Context, recipe recipes.Recipe) error
	DeleteRecipeFunc                   func(ctx context.Context, recipeID int) error
	GetRecipeFunc                      func(ctx context.Context, recipeID int) (recipes.Recipe, error)
	GetRecipeByExtractionJobFunc       func(ctx context.Context, jobID int) (recipes.Recipe, error)
	GetRecipesByAuthorFunc             func(ctx context.Context, authorID int) ([]recipes.Recipe, error)
	ListRecipesFunc                    func(ctx context.Context, filter recipes.Filter) ([]recipes.RecipeListItem, error)
	CountRecipesFunc                   func(ctx context.Context, filter recipes.Filter) (int, error)
	GetRandomRecipeIDFunc              func(ctx context.Context) (int, error)
	SearchRecipesByTitleFunc           func(ctx context.Context, query string, limit int) ([]recipes.RecipeSearchResult, error)
	SearchIngredientsFunc              func(ctx context.Context, query string, limit int) ([]string, error)
	GetImageUpdatedAtFunc              func(ctx context.Context, recipeID int) (time.Time, error)
	GetImageFunc                       func(ctx context.Context, recipeID int) (recipes.RecipeImage, error)
	GetThumbnailFunc                   func(ctx context.Context, recipeID int) (recipes.Thumbnail, error)
	SetImageFunc                       func(ctx context.Context, recipeID int, image, thumbnail []byte, updatedAt time.Time) error
	SetMissingThumbnailFunc            func(ctx context.Context, recipeID int, thumbnail []byte, imageUpdatedAt time.Time) error
	GetOrCreateTagFunc                 func(ctx context.Context, name string) (recipes.Tag, error)
	SearchTagsFunc                     func(ctx context.Context, query string, limit int) ([]recipes.Tag, error)
	GetTagsFunc                        func(ctx context.Context, recipeIDs ...int) (map[int][]recipes.Tag, error)
	AssignTagFunc                      func(ctx context.Context, recipeID, tagID int) error
	UnassignTagFunc                    func(ctx context.Context, recipeID, tagID int) error
	UnassignAllTagsFunc                func(ctx context.Context, recipeID int) error
	GetOrCreateUserTagFunc             func(ctx context.Context, userID, recipeID int, name string) (recipes.UserTag, error)
	SearchUserTagsFunc                 func(ctx context.Context, userID int, query string, limit int) ([]string, error)
	GetUserTagsFunc                    func(ctx context.Context, userID int, recipeIDs ...int) (map[int][]recipes.UserTag, error)
	GetAllUserTagsFunc                 func(ctx context.Context, userID int) ([]recipes.UserTag, error)
	DeleteUserTagFunc                  func(ctx context.Context, userID, tagID int) error
	GetCommentsFunc                    func(ctx context.Context, recipeID int) ([]recipes.Comment, error)
	GetCommentFunc                     func(ctx context.Context, commentID int) (recipes.Comment, error)
	GetCommentsByAuthorFunc            func(ctx context.Context, authorID int) ([]recipes.Comment, error)
	InsertCommentFunc                  func(ctx context.Context, comment recipes.Comment) (recipes.Comment, error)
	UpdateCommentFunc                  func(ctx context.Context, comment recipes.Comment) (recipes.Comment, error)
	DeleteImageFunc                    func(ctx context.Context, recipeID int) error
	DeleteCommentFunc                  func(ctx context.Context, commentID int) error
	DeleteCommentsOnRecipeFunc         func(ctx context.Context, recipeID int) error
	SetRecipeLanguageFunc              func(ctx context.Context, recipeID int, language domain.Language) error
	GetTranslationsFunc                func(ctx context.Context, recipeID int) ([]recipes.Translation, error)
	GetEditedTranslationsByAuthorFunc  func(ctx context.Context, authorID int) ([]recipes.Translation, error)
	SaveTranslationFunc                func(ctx context.Context, translation recipes.Translation) error
	DeleteTranslationFunc              func(ctx context.Context, recipeID int, language domain.Language) error
	GetTranslationJobsFunc             func(ctx context.Context, recipeID int) ([]recipes.TranslationJob, error)
	SaveTranslationJobFunc             func(ctx context.Context, job recipes.TranslationJob) error
	ClaimTranslationJobFunc            func(ctx context.Context, now, staleBefore time.Time) (recipes.TranslationJob, error)
	UpdateClaimedTranslationJobFunc    func(ctx context.Context, claimed, updated recipes.TranslationJob) (bool, error)
	DeleteUnfinishedTranslationJobFunc func(ctx context.Context, recipeID int, language domain.Language) error
	ListTranslationJobsFunc            func(ctx context.Context, limit, offset int) ([]recipes.TranslationJobListItem, error)
	CountTranslationJobsFunc           func(ctx context.Context) (int, error)
	InsertTranslationTryFunc           func(ctx context.Context, try recipes.TranslationTry) error
	GetTranslationTriesFunc            func(ctx context.Context, recipeID int, language domain.Language, limit int) ([]recipes.TranslationTry, error)
	InsertProposalFunc                 func(ctx context.Context, proposal recipes.Proposal, image []byte) (int, error)
	GetProposalFunc                    func(ctx context.Context, proposalID int) (recipes.Proposal, error)
	GetProposalImageFunc               func(ctx context.Context, proposalID int) ([]byte, error)
	CloseOpenProposalFunc              func(ctx context.Context, proposal recipes.Proposal) (bool, error)
	ListProposalsFunc                  func(ctx context.Context, filter recipes.ProposalFilter, limit, offset int) ([]recipes.ProposalListItem, error)
	CountProposalsFunc                 func(ctx context.Context, filter recipes.ProposalFilter) (int, error)
	GetProposalsInvolvingFunc          func(ctx context.Context, userID int) ([]recipes.Proposal, error)
}

// Atomically can't undo anything, so tests of rollbacks need a database.
func (f *RecipeRepository) Atomically(ctx context.Context, run func(tx recipes.Repository) error) error {
	return run(f)
}

func (f *RecipeRepository) InsertRecipe(ctx context.Context, recipe recipes.Recipe) (int, error) {
	if f.InsertRecipeFunc != nil {
		return f.InsertRecipeFunc(ctx, recipe)
	}
	return 0, nil
}

func (f *RecipeRepository) UpdateRecipe(ctx context.Context, recipe recipes.Recipe) error {
	if f.UpdateRecipeFunc != nil {
		return f.UpdateRecipeFunc(ctx, recipe)
	}
	return nil
}

func (f *RecipeRepository) DeleteRecipe(ctx context.Context, recipeID int) error {
	if f.DeleteRecipeFunc != nil {
		return f.DeleteRecipeFunc(ctx, recipeID)
	}
	return nil
}

func (f *RecipeRepository) GetRecipe(ctx context.Context, recipeID int) (recipes.Recipe, error) {
	if f.GetRecipeFunc != nil {
		return f.GetRecipeFunc(ctx, recipeID)
	}
	return recipes.Recipe{}, nil
}

func (f *RecipeRepository) GetRecipeByExtractionJob(ctx context.Context, jobID int) (recipes.Recipe, error) {
	if f.GetRecipeByExtractionJobFunc != nil {
		return f.GetRecipeByExtractionJobFunc(ctx, jobID)
	}
	return recipes.Recipe{}, domain.ErrNotFound
}

func (f *RecipeRepository) GetRecipesByAuthor(ctx context.Context, authorID int) ([]recipes.Recipe, error) {
	if f.GetRecipesByAuthorFunc != nil {
		return f.GetRecipesByAuthorFunc(ctx, authorID)
	}
	return nil, nil
}

func (f *RecipeRepository) ListRecipes(ctx context.Context, filter recipes.Filter) ([]recipes.RecipeListItem, error) {
	if f.ListRecipesFunc != nil {
		return f.ListRecipesFunc(ctx, filter)
	}
	return nil, nil
}

func (f *RecipeRepository) CountRecipes(ctx context.Context, filter recipes.Filter) (int, error) {
	if f.CountRecipesFunc != nil {
		return f.CountRecipesFunc(ctx, filter)
	}
	return 0, nil
}

func (f *RecipeRepository) GetRandomRecipeID(ctx context.Context) (int, error) {
	if f.GetRandomRecipeIDFunc != nil {
		return f.GetRandomRecipeIDFunc(ctx)
	}
	return 0, nil
}

func (f *RecipeRepository) SearchRecipesByTitle(ctx context.Context, query string, limit int) ([]recipes.RecipeSearchResult, error) {
	if f.SearchRecipesByTitleFunc != nil {
		return f.SearchRecipesByTitleFunc(ctx, query, limit)
	}
	return nil, nil
}

func (f *RecipeRepository) SearchIngredients(ctx context.Context, query string, limit int) ([]string, error) {
	if f.SearchIngredientsFunc != nil {
		return f.SearchIngredientsFunc(ctx, query, limit)
	}
	return nil, nil
}

func (f *RecipeRepository) GetImageUpdatedAt(ctx context.Context, recipeID int) (time.Time, error) {
	if f.GetImageUpdatedAtFunc != nil {
		return f.GetImageUpdatedAtFunc(ctx, recipeID)
	}
	return time.Time{}, domain.ErrNotFound
}

func (f *RecipeRepository) GetImage(ctx context.Context, recipeID int) (recipes.RecipeImage, error) {
	if f.GetImageFunc != nil {
		return f.GetImageFunc(ctx, recipeID)
	}
	return recipes.RecipeImage{}, domain.ErrNotFound
}

func (f *RecipeRepository) GetThumbnail(ctx context.Context, recipeID int) (recipes.Thumbnail, error) {
	if f.GetThumbnailFunc != nil {
		return f.GetThumbnailFunc(ctx, recipeID)
	}
	return recipes.Thumbnail{}, domain.ErrNotFound
}

func (f *RecipeRepository) SetImage(ctx context.Context, recipeID int, image, thumbnail []byte, updatedAt time.Time) error {
	if f.SetImageFunc != nil {
		return f.SetImageFunc(ctx, recipeID, image, thumbnail, updatedAt)
	}
	return nil
}

func (f *RecipeRepository) SetMissingThumbnail(ctx context.Context, recipeID int, thumbnail []byte, imageUpdatedAt time.Time) error {
	if f.SetMissingThumbnailFunc != nil {
		return f.SetMissingThumbnailFunc(ctx, recipeID, thumbnail, imageUpdatedAt)
	}
	return nil
}

func (f *RecipeRepository) GetOrCreateTag(ctx context.Context, name string) (recipes.Tag, error) {
	if f.GetOrCreateTagFunc != nil {
		return f.GetOrCreateTagFunc(ctx, name)
	}
	return recipes.Tag{}, nil
}

func (f *RecipeRepository) SearchTags(ctx context.Context, query string, limit int) ([]recipes.Tag, error) {
	if f.SearchTagsFunc != nil {
		return f.SearchTagsFunc(ctx, query, limit)
	}
	return nil, nil
}

func (f *RecipeRepository) GetTags(ctx context.Context, recipeIDs ...int) (map[int][]recipes.Tag, error) {
	if f.GetTagsFunc != nil {
		return f.GetTagsFunc(ctx, recipeIDs...)
	}
	return nil, nil
}

func (f *RecipeRepository) AssignTag(ctx context.Context, recipeID, tagID int) error {
	if f.AssignTagFunc != nil {
		return f.AssignTagFunc(ctx, recipeID, tagID)
	}
	return nil
}

func (f *RecipeRepository) UnassignTag(ctx context.Context, recipeID, tagID int) error {
	if f.UnassignTagFunc != nil {
		return f.UnassignTagFunc(ctx, recipeID, tagID)
	}
	return nil
}

func (f *RecipeRepository) UnassignAllTags(ctx context.Context, recipeID int) error {
	if f.UnassignAllTagsFunc != nil {
		return f.UnassignAllTagsFunc(ctx, recipeID)
	}
	return nil
}

func (f *RecipeRepository) GetOrCreateUserTag(ctx context.Context, userID, recipeID int, name string) (recipes.UserTag, error) {
	if f.GetOrCreateUserTagFunc != nil {
		return f.GetOrCreateUserTagFunc(ctx, userID, recipeID, name)
	}
	return recipes.UserTag{}, nil
}

func (f *RecipeRepository) SearchUserTags(ctx context.Context, userID int, query string, limit int) ([]string, error) {
	if f.SearchUserTagsFunc != nil {
		return f.SearchUserTagsFunc(ctx, userID, query, limit)
	}
	return nil, nil
}

func (f *RecipeRepository) GetUserTags(ctx context.Context, userID int, recipeIDs ...int) (map[int][]recipes.UserTag, error) {
	if f.GetUserTagsFunc != nil {
		return f.GetUserTagsFunc(ctx, userID, recipeIDs...)
	}
	return nil, nil
}

func (f *RecipeRepository) GetAllUserTags(ctx context.Context, userID int) ([]recipes.UserTag, error) {
	if f.GetAllUserTagsFunc != nil {
		return f.GetAllUserTagsFunc(ctx, userID)
	}
	return nil, nil
}

func (f *RecipeRepository) DeleteUserTag(ctx context.Context, userID, tagID int) error {
	if f.DeleteUserTagFunc != nil {
		return f.DeleteUserTagFunc(ctx, userID, tagID)
	}
	return nil
}

func (f *RecipeRepository) GetComments(ctx context.Context, recipeID int) ([]recipes.Comment, error) {
	if f.GetCommentsFunc != nil {
		return f.GetCommentsFunc(ctx, recipeID)
	}
	return nil, nil
}

func (f *RecipeRepository) GetComment(ctx context.Context, commentID int) (recipes.Comment, error) {
	if f.GetCommentFunc != nil {
		return f.GetCommentFunc(ctx, commentID)
	}
	return recipes.Comment{}, nil
}

func (f *RecipeRepository) GetCommentsByAuthor(ctx context.Context, authorID int) ([]recipes.Comment, error) {
	if f.GetCommentsByAuthorFunc != nil {
		return f.GetCommentsByAuthorFunc(ctx, authorID)
	}
	return nil, nil
}

func (f *RecipeRepository) InsertComment(ctx context.Context, comment recipes.Comment) (recipes.Comment, error) {
	if f.InsertCommentFunc != nil {
		return f.InsertCommentFunc(ctx, comment)
	}
	return recipes.Comment{}, nil
}

func (f *RecipeRepository) UpdateComment(ctx context.Context, comment recipes.Comment) (recipes.Comment, error) {
	if f.UpdateCommentFunc != nil {
		return f.UpdateCommentFunc(ctx, comment)
	}
	return recipes.Comment{}, nil
}

func (f *RecipeRepository) DeleteComment(ctx context.Context, commentID int) error {
	if f.DeleteCommentFunc != nil {
		return f.DeleteCommentFunc(ctx, commentID)
	}
	return nil
}

func (f *RecipeRepository) DeleteCommentsOnRecipe(ctx context.Context, recipeID int) error {
	if f.DeleteCommentsOnRecipeFunc != nil {
		return f.DeleteCommentsOnRecipeFunc(ctx, recipeID)
	}
	return nil
}

func (f *RecipeRepository) DeleteImage(ctx context.Context, recipeID int) error {
	if f.DeleteImageFunc != nil {
		return f.DeleteImageFunc(ctx, recipeID)
	}
	return nil
}

func (f *RecipeRepository) SetRecipeLanguage(ctx context.Context, recipeID int, language domain.Language) error {
	if f.SetRecipeLanguageFunc != nil {
		return f.SetRecipeLanguageFunc(ctx, recipeID, language)
	}
	return nil
}

func (f *RecipeRepository) GetTranslations(ctx context.Context, recipeID int) ([]recipes.Translation, error) {
	if f.GetTranslationsFunc != nil {
		return f.GetTranslationsFunc(ctx, recipeID)
	}
	return nil, nil
}

func (f *RecipeRepository) GetEditedTranslationsByAuthor(ctx context.Context, authorID int) ([]recipes.Translation, error) {
	if f.GetEditedTranslationsByAuthorFunc != nil {
		return f.GetEditedTranslationsByAuthorFunc(ctx, authorID)
	}
	return nil, nil
}

func (f *RecipeRepository) SaveTranslation(ctx context.Context, translation recipes.Translation) error {
	if f.SaveTranslationFunc != nil {
		return f.SaveTranslationFunc(ctx, translation)
	}
	return nil
}

func (f *RecipeRepository) DeleteTranslation(ctx context.Context, recipeID int, language domain.Language) error {
	if f.DeleteTranslationFunc != nil {
		return f.DeleteTranslationFunc(ctx, recipeID, language)
	}
	return nil
}

func (f *RecipeRepository) GetTranslationJobs(ctx context.Context, recipeID int) ([]recipes.TranslationJob, error) {
	if f.GetTranslationJobsFunc != nil {
		return f.GetTranslationJobsFunc(ctx, recipeID)
	}
	return nil, nil
}

func (f *RecipeRepository) SaveTranslationJob(ctx context.Context, job recipes.TranslationJob) error {
	if f.SaveTranslationJobFunc != nil {
		return f.SaveTranslationJobFunc(ctx, job)
	}
	return nil
}

func (f *RecipeRepository) ClaimTranslationJob(ctx context.Context, now, staleBefore time.Time) (recipes.TranslationJob, error) {
	if f.ClaimTranslationJobFunc != nil {
		return f.ClaimTranslationJobFunc(ctx, now, staleBefore)
	}
	return recipes.TranslationJob{}, domain.ErrNotFound
}

func (f *RecipeRepository) UpdateClaimedTranslationJob(ctx context.Context, claimed, updated recipes.TranslationJob) (bool, error) {
	if f.UpdateClaimedTranslationJobFunc != nil {
		return f.UpdateClaimedTranslationJobFunc(ctx, claimed, updated)
	}
	return true, nil
}

func (f *RecipeRepository) DeleteUnfinishedTranslationJob(ctx context.Context, recipeID int, language domain.Language) error {
	if f.DeleteUnfinishedTranslationJobFunc != nil {
		return f.DeleteUnfinishedTranslationJobFunc(ctx, recipeID, language)
	}
	return nil
}

func (f *RecipeRepository) ListTranslationJobs(ctx context.Context, limit, offset int) ([]recipes.TranslationJobListItem, error) {
	if f.ListTranslationJobsFunc != nil {
		return f.ListTranslationJobsFunc(ctx, limit, offset)
	}
	return nil, nil
}

func (f *RecipeRepository) CountTranslationJobs(ctx context.Context) (int, error) {
	if f.CountTranslationJobsFunc != nil {
		return f.CountTranslationJobsFunc(ctx)
	}
	return 0, nil
}

func (f *RecipeRepository) InsertTranslationTry(ctx context.Context, try recipes.TranslationTry) error {
	if f.InsertTranslationTryFunc != nil {
		return f.InsertTranslationTryFunc(ctx, try)
	}
	return nil
}

func (f *RecipeRepository) GetTranslationTries(ctx context.Context, recipeID int, language domain.Language, limit int) ([]recipes.TranslationTry, error) {
	if f.GetTranslationTriesFunc != nil {
		return f.GetTranslationTriesFunc(ctx, recipeID, language, limit)
	}
	return nil, nil
}

func (f *RecipeRepository) InsertProposal(ctx context.Context, proposal recipes.Proposal, image []byte) (int, error) {
	if f.InsertProposalFunc != nil {
		return f.InsertProposalFunc(ctx, proposal, image)
	}
	return 0, nil
}

func (f *RecipeRepository) GetProposal(ctx context.Context, proposalID int) (recipes.Proposal, error) {
	if f.GetProposalFunc != nil {
		return f.GetProposalFunc(ctx, proposalID)
	}
	return recipes.Proposal{}, domain.ErrNotFound
}

func (f *RecipeRepository) GetProposalImage(ctx context.Context, proposalID int) ([]byte, error) {
	if f.GetProposalImageFunc != nil {
		return f.GetProposalImageFunc(ctx, proposalID)
	}
	return nil, domain.ErrNotFound
}

func (f *RecipeRepository) CloseOpenProposal(ctx context.Context, proposal recipes.Proposal) (bool, error) {
	if f.CloseOpenProposalFunc != nil {
		return f.CloseOpenProposalFunc(ctx, proposal)
	}
	return true, nil
}

func (f *RecipeRepository) ListProposals(ctx context.Context, filter recipes.ProposalFilter, limit, offset int) ([]recipes.ProposalListItem, error) {
	if f.ListProposalsFunc != nil {
		return f.ListProposalsFunc(ctx, filter, limit, offset)
	}
	return nil, nil
}

func (f *RecipeRepository) CountProposals(ctx context.Context, filter recipes.ProposalFilter) (int, error) {
	if f.CountProposalsFunc != nil {
		return f.CountProposalsFunc(ctx, filter)
	}
	return 0, nil
}

func (f *RecipeRepository) GetProposalsInvolving(ctx context.Context, userID int) ([]recipes.Proposal, error) {
	if f.GetProposalsInvolvingFunc != nil {
		return f.GetProposalsInvolvingFunc(ctx, userID)
	}
	return nil, nil
}
