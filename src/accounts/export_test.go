package accounts_test

import (
	"context"
	"errors"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

// recipeData implements accounts.RecipeData.
type recipeData struct{ recipesErr, translationsErr, commentsErr, tagsErr, proposalsErr error }

func (d recipeData) GetEditedTranslationsByAuthor(context.Context, int) ([]recipes.Translation, error) {
	return []recipes.Translation{{RecipeID: 10, IsEdited: true}}, d.translationsErr
}

func (d recipeData) GetByAuthor(_ context.Context, authorID int) ([]recipes.Recipe, error) {
	return []recipes.Recipe{{ID: 10, AuthorID: authorID}}, d.recipesErr
}

func (d recipeData) GetCommentsByAuthor(_ context.Context, userID int) ([]recipes.Comment, error) {
	return []recipes.Comment{{ID: 20, AuthorID: userID}}, d.commentsErr
}

func (d recipeData) GetAllUserTags(_ context.Context, userID int) ([]recipes.UserTag, error) {
	return []recipes.UserTag{{UserID: userID, Name: "favorite"}}, d.tagsErr
}

func (d recipeData) GetProposalsInvolving(_ context.Context, userID int) ([]recipes.Proposal, error) {
	return []recipes.Proposal{{ID: 30, ProposerID: userID}}, d.proposalsErr
}

func (d recipeData) CountProposalsToReview(context.Context, domain.Actor) (int, error) {
	return 0, nil
}

func TestService_ExportData_ContainsEverythingOfTheUser(t *testing.T) {
	service, _ := newService(&fakes.AccountRepository{GetUserFunc: returnsUser(accounts.User{ID: 1, IsActive: true})})
	service.Recipes = recipeData{}

	export, err := service.ExportData(context.Background(), member)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if export.User.ID != 1 || !export.ExportedAt.Equal(now) || export.Preferences != accounts.DefaultPreferences(1) {
		t.Errorf("unexpected export: %+v", export)
	}
	if len(export.Recipes) != 1 || export.Recipes[0].AuthorID != 1 || len(export.Translations) != 1 || len(export.Comments) != 1 || len(export.UserTags) != 1 || len(export.Proposals) != 1 {
		t.Errorf("unexpected contents: %+v", export)
	}
}

func TestService_ExportData_ReturnsErrorWhenSomethingCannotBeLoaded(t *testing.T) {
	tests := map[string]struct {
		data           recipeData
		preferencesErr error
	}{
		"preferences":   {preferencesErr: errRepo},
		"recipes":       {data: recipeData{recipesErr: errRepo}},
		"translations":  {data: recipeData{translationsErr: errRepo}},
		"comments":      {data: recipeData{commentsErr: errRepo}},
		"personal tags": {data: recipeData{tagsErr: errRepo}},
		"proposals":     {data: recipeData{proposalsErr: errRepo}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			service, _ := newService(&fakes.AccountRepository{
				GetUserFunc: returnsUser(accounts.User{ID: 1, IsActive: true}),
				GetPreferencesFunc: func(context.Context, int) (accounts.Preferences, error) {
					return accounts.Preferences{}, tt.preferencesErr
				},
			})
			service.Recipes = tt.data

			if _, err := service.ExportData(context.Background(), member); !errors.Is(err, errRepo) {
				t.Errorf("expected the repository error, got %v", err)
			}
		})
	}
}

func TestService_ExportData_ReturnsErrorWhenThereIsNoUser(t *testing.T) {
	service, _ := newService(&fakes.AccountRepository{})
	if _, err := service.ExportData(context.Background(), visitor); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}
