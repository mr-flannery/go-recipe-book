package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/mr-flannery/go-recipe-book/src/models"
)

type TagStore struct {
	db *sql.DB
}

func NewTagStore(db *sql.DB) *TagStore {
	return &TagStore{db: db}
}

func (s *TagStore) GetOrCreate(ctx context.Context, name string) (models.Tag, error) {
	normalizedName := strings.ToLower(strings.TrimSpace(name))
	if normalizedName == "" {
		return models.Tag{}, fmt.Errorf("tag name cannot be empty")
	}

	var tag models.Tag
	err := s.db.QueryRowContext(ctx, "SELECT id, name FROM tags WHERE name = $1", normalizedName).Scan(&tag.ID, &tag.Name)
	if err == nil {
		return tag, nil
	}
	if err != sql.ErrNoRows {
		return models.Tag{}, fmt.Errorf("failed to query tag: %v", err)
	}

	// Another request may have created the tag since the query above. DO NOTHING would not return the existing row.
	err = s.db.QueryRowContext(ctx, "INSERT INTO tags (name) VALUES ($1) ON CONFLICT (name) DO UPDATE SET name = EXCLUDED.name RETURNING id, name", normalizedName).Scan(&tag.ID, &tag.Name)
	if err != nil {
		return models.Tag{}, fmt.Errorf("failed to create tag: %v", err)
	}

	return tag, nil
}

func (s *TagStore) Search(ctx context.Context, query string) ([]models.Tag, error) {
	searchPattern := "%" + strings.ToLower(strings.TrimSpace(query)) + "%"
	rows, err := s.db.QueryContext(ctx, "SELECT id, name FROM tags WHERE name LIKE $1 ORDER BY name LIMIT 20", searchPattern)
	if err != nil {
		return nil, fmt.Errorf("failed to search tags: %v", err)
	}
	defer rows.Close()

	var tags []models.Tag
	for rows.Next() {
		var tag models.Tag
		if err := rows.Scan(&tag.ID, &tag.Name); err != nil {
			return nil, fmt.Errorf("failed to scan tag: %v", err)
		}
		tags = append(tags, tag)
	}

	return tags, nil
}

func (s *TagStore) GetByRecipeID(ctx context.Context, recipeID int) ([]models.Tag, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT t.id, t.name 
		FROM tags t 
		INNER JOIN recipe_tags rt ON t.id = rt.tag_id 
		WHERE rt.recipe_id = $1 
		ORDER BY t.name`, recipeID)
	if err != nil {
		return nil, fmt.Errorf("failed to get tags: %v", err)
	}
	defer rows.Close()

	var tags []models.Tag
	for rows.Next() {
		var tag models.Tag
		if err := rows.Scan(&tag.ID, &tag.Name); err != nil {
			return nil, fmt.Errorf("failed to scan tag: %v", err)
		}
		tags = append(tags, tag)
	}

	return tags, nil
}

func (s *TagStore) GetForRecipes(ctx context.Context, recipeIDs []int) (map[int][]models.Tag, error) {
	result := make(map[int][]models.Tag)
	if len(recipeIDs) == 0 {
		return result, nil
	}

	placeholders := make([]string, len(recipeIDs))
	args := make([]interface{}, len(recipeIDs))
	for i, id := range recipeIDs {
		placeholders[i] = fmt.Sprintf("$%d", i+1)
		args[i] = id
	}

	query := fmt.Sprintf(`
		SELECT rt.recipe_id, t.id, t.name 
		FROM tags t 
		INNER JOIN recipe_tags rt ON t.id = rt.tag_id 
		WHERE rt.recipe_id IN (%s) 
		ORDER BY rt.recipe_id, t.name`, strings.Join(placeholders, ","))

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to get tags: %v", err)
	}
	defer rows.Close()

	for rows.Next() {
		var recipeID int
		var tag models.Tag
		if err := rows.Scan(&recipeID, &tag.ID, &tag.Name); err != nil {
			return nil, fmt.Errorf("failed to scan tag: %v", err)
		}
		result[recipeID] = append(result[recipeID], tag)
	}

	return result, nil
}
