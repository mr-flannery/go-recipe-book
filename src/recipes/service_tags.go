package recipes

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

var errTagNameRequired = domain.Invalid("Tag name is required")

// ensureTags returns the tags with the given names, creating missing ones. Blank names are skipped.
func (s *Service) ensureTags(ctx context.Context, names []string) ([]Tag, error) {
	var tags []Tag
	for _, name := range NormalizeTagNames(names) {
		tag, err := s.repo.GetOrCreateTag(ctx, name)
		if err != nil {
			return nil, fmt.Errorf("failed to ensure tag %q exists: %w", name, err)
		}
		tags = append(tags, tag)
	}
	return tags, nil
}

func (s *Service) getTagsOrNone(ctx context.Context, recipeIDs ...int) map[int][]Tag {
	tags, err := s.repo.GetTags(ctx, recipeIDs...)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to load tags", "error", err)
	}
	return tags
}

func (s *Service) getUserTagsOrNone(ctx context.Context, actor domain.Actor, recipeIDs ...int) map[int][]UserTag {
	if actor.IsAnonymous() {
		return nil
	}
	tags, err := s.repo.GetUserTags(ctx, actor.UserID, recipeIDs...)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to load personal tags", "error", err)
	}
	return tags
}

func (s *Service) SearchTags(ctx context.Context, query string) ([]Tag, error) {
	return s.repo.SearchTags(ctx, NormalizeTagName(query), maxTagSearchResults)
}

// SearchUserTags only finds the actor's own personal tags.
func (s *Service) SearchUserTags(ctx context.Context, actor domain.Actor, query string) ([]string, error) {
	return s.repo.SearchUserTags(ctx, actor.UserID, NormalizeTagName(query), maxTagSearchResults)
}

// AddTag adds a tag that everyone sees, which only the recipe's author may do.
func (s *Service) AddTag(ctx context.Context, actor domain.Actor, recipeID int, name string) (Tag, error) {
	if _, err := s.getEditable(ctx, actor, recipeID); err != nil {
		return Tag{}, err
	}
	name = NormalizeTagName(name)
	if name == "" {
		return Tag{}, errTagNameRequired
	}
	tag, err := s.repo.GetOrCreateTag(ctx, name)
	if err != nil {
		return Tag{}, err
	}
	return tag, s.repo.AssignTag(ctx, recipeID, tag.ID)
}

func (s *Service) RemoveTag(ctx context.Context, actor domain.Actor, recipeID, tagID int) error {
	if _, err := s.getEditable(ctx, actor, recipeID); err != nil {
		return err
	}
	return s.repo.UnassignTag(ctx, recipeID, tagID)
}

// AddUserTag adds a personal tag that only the actor sees, so any recipe can get one.
func (s *Service) AddUserTag(ctx context.Context, actor domain.Actor, recipeID int, name string) error {
	if actor.IsAnonymous() {
		return domain.ErrForbidden
	}
	if _, err := s.getRecipe(ctx, recipeID); err != nil {
		return err
	}
	name = NormalizeTagName(name)
	if name == "" {
		return errTagNameRequired
	}
	_, err := s.repo.GetOrCreateUserTag(ctx, actor.UserID, recipeID, name)
	return err
}

func (s *Service) RemoveUserTag(ctx context.Context, actor domain.Actor, tagID int) error {
	return s.repo.DeleteUserTag(ctx, actor.UserID, tagID)
}

func (s *Service) GetAllUserTags(ctx context.Context, userID int) ([]UserTag, error) {
	return s.repo.GetAllUserTags(ctx, userID)
}
