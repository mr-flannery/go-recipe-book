package postgres

import (
	"context"

	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

const commentColumns = "id, recipe_id, COALESCE(author_id, 0), content_md, created_at, updated_at"

func scanComment(row scanner) (recipes.Comment, error) {
	var comment recipes.Comment
	err := row.Scan(&comment.ID, &comment.RecipeID, &comment.AuthorID, &comment.ContentMD, &comment.CreatedAt, &comment.UpdatedAt)
	return comment, notFoundOr(err)
}

func (r *RecipeRepository) GetComments(ctx context.Context, recipeID int) ([]recipes.Comment, error) {
	return queryAll(ctx, r, "comments", func(row scanner) (recipes.Comment, error) {
		var comment recipes.Comment
		err := row.Scan(&comment.ID, &comment.RecipeID, &comment.AuthorID, &comment.ContentMD, &comment.CreatedAt, &comment.UpdatedAt, &comment.AuthorUsername)
		return comment, err
	}, `
		SELECT c.id, c.recipe_id, COALESCE(c.author_id, 0), c.content_md, c.created_at, c.updated_at, COALESCE(u.username, '')
		FROM comments c
		LEFT JOIN users u ON c.author_id = u.id
		WHERE c.recipe_id = $1
		ORDER BY c.created_at DESC`, recipeID)
}

func (r *RecipeRepository) GetComment(ctx context.Context, commentID int) (recipes.Comment, error) {
	return scanComment(r.QueryRowContext(ctx, "SELECT "+commentColumns+" FROM comments WHERE id = $1", commentID))
}

func (r *RecipeRepository) GetCommentsByAuthor(ctx context.Context, authorID int) ([]recipes.Comment, error) {
	return queryAll(ctx, r, "comments", scanComment, "SELECT "+commentColumns+" FROM comments WHERE author_id = $1 ORDER BY created_at DESC", authorID)
}

func (r *RecipeRepository) InsertComment(ctx context.Context, comment recipes.Comment) (recipes.Comment, error) {
	return scanComment(r.QueryRowContext(ctx,
		"INSERT INTO comments (recipe_id, author_id, content_md, created_at, updated_at) VALUES ($1, $2, $3, $4, $5) RETURNING "+commentColumns,
		comment.RecipeID, comment.AuthorID, comment.ContentMD, comment.CreatedAt, comment.UpdatedAt))
}

func (r *RecipeRepository) UpdateComment(ctx context.Context, comment recipes.Comment) (recipes.Comment, error) {
	return scanComment(r.QueryRowContext(ctx,
		"UPDATE comments SET content_md = $1, updated_at = $2 WHERE id = $3 RETURNING "+commentColumns,
		comment.ContentMD, comment.UpdatedAt, comment.ID))
}

func (r *RecipeRepository) DeleteComment(ctx context.Context, commentID int) error {
	_, err := r.ExecContext(ctx, "DELETE FROM comments WHERE id = $1", commentID)
	return err
}

func (r *RecipeRepository) DeleteCommentsOnRecipe(ctx context.Context, recipeID int) error {
	_, err := r.ExecContext(ctx, "DELETE FROM comments WHERE recipe_id = $1", recipeID)
	return err
}
