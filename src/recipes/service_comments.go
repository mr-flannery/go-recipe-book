package recipes

import (
	"context"
	"strings"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

func validateCommentContent(content string) error {
	if strings.TrimSpace(content) == "" {
		return domain.Invalid("Comment content is required")
	}
	return nil
}

func (s *Service) AddComment(ctx context.Context, actor domain.Actor, recipeID int, content string) (Comment, error) {
	if actor.IsAnonymous() {
		return Comment{}, domain.ErrForbidden
	}
	if err := validateCommentContent(content); err != nil {
		return Comment{}, err
	}
	now := s.now()
	return s.repo.InsertComment(ctx, Comment{
		RecipeID:  recipeID,
		AuthorID:  actor.UserID,
		ContentMD: content,
		CreatedAt: now,
		UpdatedAt: now,
	})
}

func (s *Service) UpdateComment(ctx context.Context, actor domain.Actor, commentID int, content string) (Comment, error) {
	comment, err := s.getEditableComment(ctx, actor, commentID)
	if err != nil {
		return Comment{}, err
	}
	if err := validateCommentContent(content); err != nil {
		return Comment{}, err
	}
	comment.ContentMD = content
	comment.UpdatedAt = s.now()
	return s.repo.UpdateComment(ctx, comment)
}

func (s *Service) DeleteComment(ctx context.Context, actor domain.Actor, commentID int) error {
	if _, err := s.getEditableComment(ctx, actor, commentID); err != nil {
		return err
	}
	return s.repo.DeleteComment(ctx, commentID)
}

func (s *Service) getEditableComment(ctx context.Context, actor domain.Actor, commentID int) (Comment, error) {
	comment, err := s.repo.GetComment(ctx, commentID)
	if err != nil {
		return Comment{}, &domain.LookupError{Err: err}
	}
	if !comment.CanBeEditedBy(actor) {
		return Comment{}, domain.ErrForbidden
	}
	return comment, nil
}

func (s *Service) GetCommentsByAuthor(ctx context.Context, authorID int) ([]Comment, error) {
	return s.repo.GetCommentsByAuthor(ctx, authorID)
}
