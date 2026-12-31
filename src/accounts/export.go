package accounts

import (
	"context"
	"fmt"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

// DataExport is everything that a user has entered.
type DataExport struct {
	ExportedAt  time.Time
	User        User
	Preferences Preferences
	Recipes     []recipes.Recipe
	// Translations are only those that the user has edited.
	Translations []recipes.Translation
	Comments     []recipes.Comment
	UserTags     []recipes.UserTag
	// Proposals also contain those of others that the user has answered.
	Proposals []recipes.Proposal
}

// ExportData fails if anything can't be loaded, because users may delete their account
// after exporting and would not notice that something is missing.
func (s *Service) ExportData(ctx context.Context, actor domain.Actor) (DataExport, error) {
	user, err := s.ActiveUser(ctx, actor.UserID)
	if err != nil {
		return DataExport{}, err
	}
	export := DataExport{ExportedAt: s.Now(), User: user}

	if export.Preferences, err = s.GetPreferences(ctx, user.ID); err != nil {
		return DataExport{}, fmt.Errorf("failed to load preferences: %w", err)
	}
	if export.Recipes, err = s.Recipes.GetByAuthor(ctx, user.ID); err != nil {
		return DataExport{}, fmt.Errorf("failed to load recipes: %w", err)
	}
	if export.Translations, err = s.Recipes.GetEditedTranslationsByAuthor(ctx, user.ID); err != nil {
		return DataExport{}, fmt.Errorf("failed to load translations: %w", err)
	}
	if export.Comments, err = s.Recipes.GetCommentsByAuthor(ctx, user.ID); err != nil {
		return DataExport{}, fmt.Errorf("failed to load comments: %w", err)
	}
	if export.UserTags, err = s.Recipes.GetAllUserTags(ctx, user.ID); err != nil {
		return DataExport{}, fmt.Errorf("failed to load personal tags: %w", err)
	}
	if export.Proposals, err = s.Recipes.GetProposalsInvolving(ctx, user.ID); err != nil {
		return DataExport{}, fmt.Errorf("failed to load proposals: %w", err)
	}
	return export, nil
}
