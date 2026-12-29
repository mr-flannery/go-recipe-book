package postgres

import (
	"context"
	"fmt"

	"github.com/lib/pq"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

func scanUserTag(row scanner) (recipes.UserTag, error) {
	var tag recipes.UserTag
	err := row.Scan(&tag.ID, &tag.UserID, &tag.RecipeID, &tag.Name)
	return tag, err
}

func (r *RecipeRepository) GetOrCreateUserTag(ctx context.Context, userID, recipeID int, name string) (recipes.UserTag, error) {
	// DO NOTHING would not return the existing row.
	tag, err := scanUserTag(r.QueryRowContext(ctx,
		"INSERT INTO user_tags (user_id, recipe_id, name) VALUES ($1, $2, $3) ON CONFLICT (user_id, recipe_id, name) DO UPDATE SET name = EXCLUDED.name RETURNING id, user_id, recipe_id, name",
		userID, recipeID, name))
	if err != nil {
		return recipes.UserTag{}, fmt.Errorf("failed to create user tag: %w", err)
	}
	return tag, nil
}

func (r *RecipeRepository) SearchUserTags(ctx context.Context, userID int, query string, limit int) ([]string, error) {
	return queryAll(ctx, r, "user tags", scanValue[string],
		"SELECT DISTINCT name FROM user_tags WHERE user_id = $1 AND name LIKE $2 ORDER BY name LIMIT $3",
		userID, containsPattern(query), limit)
}

func (r *RecipeRepository) GetUserTags(ctx context.Context, userID int, recipeIDs ...int) (map[int][]recipes.UserTag, error) {
	tags, err := queryAll(ctx, r, "user tags", scanUserTag,
		"SELECT id, user_id, recipe_id, name FROM user_tags WHERE user_id = $1 AND recipe_id = ANY($2) ORDER BY recipe_id, name",
		userID, pq.Array(recipeIDs))
	if err != nil {
		return nil, err
	}

	result := make(map[int][]recipes.UserTag)
	for _, tag := range tags {
		result[tag.RecipeID] = append(result[tag.RecipeID], tag)
	}
	return result, nil
}

func (r *RecipeRepository) GetAllUserTags(ctx context.Context, userID int) ([]recipes.UserTag, error) {
	return queryAll(ctx, r, "user tags", scanUserTag,
		"SELECT id, user_id, recipe_id, name FROM user_tags WHERE user_id = $1 ORDER BY recipe_id, name", userID)
}

func (r *RecipeRepository) DeleteUserTag(ctx context.Context, userID, tagID int) error {
	if _, err := r.ExecContext(ctx, "DELETE FROM user_tags WHERE id = $1 AND user_id = $2", tagID, userID); err != nil {
		return fmt.Errorf("failed to remove user tag: %w", err)
	}
	return nil
}
