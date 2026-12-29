package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

func scanTag(row scanner) (recipes.Tag, error) {
	var tag recipes.Tag
	err := row.Scan(&tag.ID, &tag.Name)
	return tag, err
}

func (r *RecipeRepository) GetOrCreateTag(ctx context.Context, name string) (recipes.Tag, error) {
	tag, err := scanTag(r.QueryRowContext(ctx, "SELECT id, name FROM tags WHERE name = $1", name))
	if err == nil {
		return tag, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return recipes.Tag{}, fmt.Errorf("failed to query tag: %w", err)
	}

	// Another request may have created the tag since the query above. DO NOTHING would not return the existing row.
	tag, err = scanTag(r.QueryRowContext(ctx, "INSERT INTO tags (name) VALUES ($1) ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name RETURNING id, name", name))
	if err != nil {
		return recipes.Tag{}, fmt.Errorf("failed to create tag: %w", err)
	}
	return tag, nil
}

func (r *RecipeRepository) SearchTags(ctx context.Context, query string, limit int) ([]recipes.Tag, error) {
	return queryAll(ctx, r, "tags", scanTag, "SELECT id, name FROM tags WHERE name LIKE $1 ORDER BY name LIMIT $2", containsPattern(query), limit)
}

func (r *RecipeRepository) GetTags(ctx context.Context, recipeIDs ...int) (map[int][]recipes.Tag, error) {
	type assignment struct {
		recipeID int
		tag      recipes.Tag
	}
	assignments, err := queryAll(ctx, r, "tags of recipes", func(row scanner) (assignment, error) {
		var a assignment
		err := row.Scan(&a.recipeID, &a.tag.ID, &a.tag.Name)
		return a, err
	}, `
		SELECT rt.recipe_id, t.id, t.name
		FROM tags t
		INNER JOIN recipe_tags rt ON t.id = rt.tag_id
		WHERE rt.recipe_id = ANY($1)
		ORDER BY rt.recipe_id, t.name`, pq.Array(recipeIDs))
	if err != nil {
		return nil, err
	}

	result := make(map[int][]recipes.Tag)
	for _, a := range assignments {
		result[a.recipeID] = append(result[a.recipeID], a.tag)
	}
	return result, nil
}

func (r *RecipeRepository) AssignTag(ctx context.Context, recipeID, tagID int) error {
	if _, err := r.ExecContext(ctx, "INSERT INTO recipe_tags (recipe_id, tag_id) VALUES ($1, $2) ON CONFLICT DO NOTHING", recipeID, tagID); err != nil {
		return fmt.Errorf("failed to assign tag to recipe: %w", err)
	}
	return nil
}

func (r *RecipeRepository) UnassignTag(ctx context.Context, recipeID, tagID int) error {
	if _, err := r.ExecContext(ctx, "DELETE FROM recipe_tags WHERE recipe_id = $1 AND tag_id = $2", recipeID, tagID); err != nil {
		return fmt.Errorf("failed to unassign tag from recipe: %w", err)
	}
	return nil
}

func (r *RecipeRepository) UnassignAllTags(ctx context.Context, recipeID int) error {
	if _, err := r.ExecContext(ctx, "DELETE FROM recipe_tags WHERE recipe_id = $1", recipeID); err != nil {
		return fmt.Errorf("failed to unassign tags from recipe: %w", err)
	}
	return nil
}
