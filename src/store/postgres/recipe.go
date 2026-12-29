package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/logging"
	"github.com/mr-flannery/go-recipe-book/src/models"
	"github.com/mr-flannery/go-recipe-book/src/store"
	"github.com/mr-flannery/go-recipe-book/src/utils"
)

type RecipeStore struct {
	db *sql.DB
	// thumbnailSlot limits thumbnail generation to one image at a time, because
	// a decoded image can take up a large part of a small instance's memory.
	thumbnailSlot chan struct{}
}

func NewRecipeStore(db *sql.DB) *RecipeStore {
	return &RecipeStore{db: db, thumbnailSlot: make(chan struct{}, 1)}
}

const imageUpdatedAtExpr = "COALESCE(r.image_updated_at, r.created_at, 'epoch')"

// Recipes without an image can have an empty image instead of NULL.
// octet_length does not need to read the image itself.
const hasImageExpr = "COALESCE(octet_length(r.image), 0) > 0"

const nullableImageUpdatedAtExpr = "CASE WHEN " + hasImageExpr + " THEN " + imageUpdatedAtExpr + " END"

const recipeColumns = "r.id, r.title, COALESCE(r.description, ''), r.ingredients_md, r.instructions_md, r.prep_time, r.cook_time, r.calories, COALESCE(r.source, ''), r.author_id, " + nullableImageUpdatedAtExpr + ", r.parent_id, r.extraction_job_id, r.created_at, r.updated_at"

func scanRecipe(row interface{ Scan(dest ...any) error }) (models.Recipe, error) {
	var recipe models.Recipe
	err := row.Scan(&recipe.ID, &recipe.Title, &recipe.Description, &recipe.IngredientsMD, &recipe.InstructionsMD, &recipe.PrepTime, &recipe.CookTime, &recipe.Calories, &recipe.Source, &recipe.AuthorID, &recipe.ImageUpdatedAt, &recipe.ParentID, &recipe.ExtractionJobID, &recipe.CreatedAt, &recipe.UpdatedAt)
	if err != nil {
		return models.Recipe{}, err
	}
	return recipe, nil
}

const assignTagQuery = "INSERT INTO recipe_tags (recipe_id, tag_id) VALUES ($1, $2) ON CONFLICT DO NOTHING"

func (s *RecipeStore) Save(ctx context.Context, recipe models.Recipe, tags []models.Tag) (int, error) {
	query := `INSERT INTO recipes (title, description, ingredients_md, instructions_md, prep_time, cook_time, calories, source, author_id, parent_id, created_at, updated_at, image, image_thumbnail, image_updated_at, extraction_job_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		ON CONFLICT (extraction_job_id) DO NOTHING RETURNING id`

	now := time.Now()
	var image, thumbnail, imageUpdatedAt any
	if len(recipe.Image) > 0 {
		generated, err := s.generateThumbnail(ctx, recipe.Image)
		if err != nil {
			return 0, err
		}
		image, thumbnail, imageUpdatedAt = recipe.Image, generated, now
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	var id int
	err = tx.QueryRowContext(ctx, query, recipe.Title, recipe.Description, recipe.IngredientsMD, recipe.InstructionsMD, recipe.PrepTime, recipe.CookTime, recipe.Calories, recipe.Source, recipe.AuthorID, recipe.ParentID, now, now, image, thumbnail, imageUpdatedAt, recipe.ExtractionJobID).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, store.ErrJobHasRecipe
	}
	if err != nil {
		return 0, err
	}

	if err := assignTags(ctx, tx, id, tags); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return id, nil
}

func assignTags(ctx context.Context, tx *sql.Tx, recipeID int, tags []models.Tag) error {
	for _, tag := range tags {
		if _, err := tx.ExecContext(ctx, assignTagQuery, recipeID, tag.ID); err != nil {
			return fmt.Errorf("failed to assign tag to recipe: %w", err)
		}
	}
	return nil
}

func (s *RecipeStore) GetByID(ctx context.Context, id string) (models.Recipe, error) {
	return scanRecipe(s.db.QueryRowContext(ctx, "SELECT "+recipeColumns+" FROM recipes r WHERE r.id = $1", id))
}

func (s *RecipeStore) GetByExtractionJobID(ctx context.Context, jobID int) (models.Recipe, error) {
	return scanRecipe(s.db.QueryRowContext(ctx, "SELECT "+recipeColumns+" FROM recipes r WHERE r.extraction_job_id = $1", jobID))
}

func (s *RecipeStore) Update(ctx context.Context, recipe models.Recipe, tags []models.Tag) error {
	now := time.Now()
	query := "UPDATE recipes SET title = $1, description = $2, ingredients_md = $3, instructions_md = $4, prep_time = $5, cook_time = $6, calories = $7, source = $8, updated_at = $9"
	args := []any{recipe.Title, recipe.Description, recipe.IngredientsMD, recipe.InstructionsMD, recipe.PrepTime, recipe.CookTime, recipe.Calories, recipe.Source, now, recipe.ID}

	if len(recipe.Image) > 0 {
		thumbnail, err := s.generateThumbnail(ctx, recipe.Image)
		if err != nil {
			return err
		}
		query += ", image = $11, image_thumbnail = $12, image_updated_at = $13"
		args = append(args, recipe.Image, thumbnail, now)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Updating the recipe first locks its row. Otherwise, concurrent updates could mix their tags.
	if _, err := tx.ExecContext(ctx, query+" WHERE id = $10", args...); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM recipe_tags WHERE recipe_id = $1", recipe.ID); err != nil {
		return fmt.Errorf("failed to clear existing tags: %w", err)
	}
	if err := assignTags(ctx, tx, recipe.ID, tags); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit transaction: %w", err)
	}
	return nil
}

func (s *RecipeStore) AssignTag(ctx context.Context, recipeID, tagID int) error {
	if _, err := s.db.ExecContext(ctx, assignTagQuery, recipeID, tagID); err != nil {
		return fmt.Errorf("failed to assign tag to recipe: %w", err)
	}
	return nil
}

func (s *RecipeStore) UnassignTag(ctx context.Context, recipeID, tagID int) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM recipe_tags WHERE recipe_id = $1 AND tag_id = $2", recipeID, tagID); err != nil {
		return fmt.Errorf("failed to unassign tag from recipe: %w", err)
	}
	return nil
}

func (s *RecipeStore) Delete(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM recipes WHERE id = $1", id)
	return err
}

func (s *RecipeStore) GetAll(ctx context.Context) ([]models.Recipe, error) {
	return s.queryRecipes(ctx, "SELECT "+recipeColumns+" FROM recipes r")
}

func (s *RecipeStore) GetByAuthorID(ctx context.Context, authorID int) ([]models.Recipe, error) {
	return s.queryRecipes(ctx, "SELECT "+recipeColumns+" FROM recipes r WHERE r.author_id = $1 ORDER BY r.created_at DESC", authorID)
}

func (s *RecipeStore) queryRecipes(ctx context.Context, query string, args ...any) ([]models.Recipe, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch recipes: %v", err)
	}
	defer rows.Close()

	var recipes []models.Recipe
	for rows.Next() {
		recipe, err := scanRecipe(rows)
		if err != nil {
			return nil, fmt.Errorf("failed to scan recipe: %v", err)
		}
		recipes = append(recipes, recipe)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating over recipes: %v", err)
	}

	return recipes, nil
}

// recipeListColumns derives the first line of the instructions and the number
// of ingredients (lines starting with a list marker or digit) in the database,
// so that the full texts are not transferred.
const recipeListColumns = `r.id, r.title,
	COALESCE(left(substring(r.instructions_md from '\S[^\n]*'), 500), ''),
	(SELECT COUNT(*) FROM regexp_split_to_table(r.ingredients_md, '\n') AS line WHERE line ~ '^\s*[-*0-9]'),
	r.prep_time, r.cook_time, r.calories, r.author_id, ` + nullableImageUpdatedAtExpr

func (s *RecipeStore) GetFiltered(ctx context.Context, params models.FilterParams) ([]models.RecipeListItem, error) {
	query := "SELECT DISTINCT r.id, r.created_at FROM recipes r"
	args := []interface{}{}
	argIndex := 1

	if len(params.Tags) > 0 || params.Search != "" {
		query += " LEFT JOIN recipe_tags rt ON r.id = rt.recipe_id LEFT JOIN tags t ON rt.tag_id = t.id"
	}

	if len(params.UserTags) > 0 || (params.Search != "" && params.UserID > 0) {
		query += " LEFT JOIN user_tags ut ON r.id = ut.recipe_id"
		if params.UserID > 0 {
			query += fmt.Sprintf(" AND ut.user_id = $%d", argIndex)
			args = append(args, params.UserID)
			argIndex++
		}
	}

	query += " WHERE 1=1"

	if params.Search != "" {
		searchPattern := "%" + strings.ToLower(params.Search) + "%"
		if params.UserID > 0 {
			query += fmt.Sprintf(" AND (LOWER(r.title) LIKE $%d OR LOWER(r.ingredients_md) LIKE $%d OR LOWER(r.instructions_md) LIKE $%d OR LOWER(t.name) LIKE $%d OR LOWER(ut.name) LIKE $%d)", argIndex, argIndex, argIndex, argIndex, argIndex)
		} else {
			query += fmt.Sprintf(" AND (LOWER(r.title) LIKE $%d OR LOWER(r.ingredients_md) LIKE $%d OR LOWER(r.instructions_md) LIKE $%d OR LOWER(t.name) LIKE $%d)", argIndex, argIndex, argIndex, argIndex)
		}
		args = append(args, searchPattern)
		argIndex++
	}

	for _, tagName := range params.Tags {
		normalizedTag := strings.ToLower(strings.TrimSpace(tagName))
		if normalizedTag == "" {
			continue
		}
		query += fmt.Sprintf(" AND r.id IN (SELECT rt2.recipe_id FROM recipe_tags rt2 INNER JOIN tags t2 ON rt2.tag_id = t2.id WHERE t2.name = $%d)", argIndex)
		args = append(args, normalizedTag)
		argIndex++
	}

	if params.UserID > 0 && len(params.UserTags) > 0 {
		for _, tagName := range params.UserTags {
			normalizedTag := strings.ToLower(strings.TrimSpace(tagName))
			if normalizedTag == "" {
				continue
			}
			query += fmt.Sprintf(" AND r.id IN (SELECT ut2.recipe_id FROM user_tags ut2 WHERE ut2.user_id = $%d AND ut2.name = $%d)", argIndex, argIndex+1)
			args = append(args, params.UserID, normalizedTag)
			argIndex += 2
		}
	}

	if params.CaloriesValue > 0 && params.CaloriesOp != "" {
		switch params.CaloriesOp {
		case "eq":
			query += fmt.Sprintf(" AND r.calories = $%d", argIndex)
		case "gt":
			query += fmt.Sprintf(" AND r.calories > $%d", argIndex)
		case "gte":
			query += fmt.Sprintf(" AND r.calories >= $%d", argIndex)
		case "lt":
			query += fmt.Sprintf(" AND r.calories < $%d", argIndex)
		case "lte":
			query += fmt.Sprintf(" AND r.calories <= $%d", argIndex)
		}
		args = append(args, params.CaloriesValue)
		argIndex++
	}

	if params.PrepTimeValue > 0 && params.PrepTimeOp != "" {
		switch params.PrepTimeOp {
		case "eq":
			query += fmt.Sprintf(" AND r.prep_time = $%d", argIndex)
		case "gt":
			query += fmt.Sprintf(" AND r.prep_time > $%d", argIndex)
		case "gte":
			query += fmt.Sprintf(" AND r.prep_time >= $%d", argIndex)
		case "lt":
			query += fmt.Sprintf(" AND r.prep_time < $%d", argIndex)
		case "lte":
			query += fmt.Sprintf(" AND r.prep_time <= $%d", argIndex)
		}
		args = append(args, params.PrepTimeValue)
		argIndex++
	}

	if params.CookTimeValue > 0 && params.CookTimeOp != "" {
		switch params.CookTimeOp {
		case "eq":
			query += fmt.Sprintf(" AND r.cook_time = $%d", argIndex)
		case "gt":
			query += fmt.Sprintf(" AND r.cook_time > $%d", argIndex)
		case "gte":
			query += fmt.Sprintf(" AND r.cook_time >= $%d", argIndex)
		case "lt":
			query += fmt.Sprintf(" AND r.cook_time < $%d", argIndex)
		case "lte":
			query += fmt.Sprintf(" AND r.cook_time <= $%d", argIndex)
		}
		args = append(args, params.CookTimeValue)
		argIndex++
	}

	if params.AuthorID > 0 {
		query += fmt.Sprintf(" AND r.author_id = $%d", argIndex)
		args = append(args, params.AuthorID)
		argIndex++
	}

	query += " ORDER BY r.created_at DESC, r.id DESC"

	if params.Limit > 0 {
		query += fmt.Sprintf(" LIMIT $%d", argIndex)
		args = append(args, params.Limit)
		argIndex++
	}

	if params.Offset > 0 {
		query += fmt.Sprintf(" OFFSET $%d", argIndex)
		args = append(args, params.Offset)
		argIndex++
	}

	query = "SELECT " + recipeListColumns + " FROM recipes r JOIN (" + query + ") page ON page.id = r.id ORDER BY r.created_at DESC, r.id DESC"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch filtered recipes: %v", err)
	}
	defer rows.Close()

	var recipes []models.RecipeListItem
	for rows.Next() {
		var recipe models.RecipeListItem
		var firstInstruction string
		if err := rows.Scan(&recipe.ID, &recipe.Title, &firstInstruction, &recipe.IngredientCount, &recipe.PrepTime, &recipe.CookTime, &recipe.Calories, &recipe.AuthorID, &recipe.ImageUpdatedAt); err != nil {
			return nil, fmt.Errorf("failed to scan recipe: %v", err)
		}
		recipe.Summary = models.SummarizeInstructions(firstInstruction)
		recipes = append(recipes, recipe)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating over filtered recipes: %v", err)
	}

	return recipes, nil
}

func (s *RecipeStore) CountFiltered(ctx context.Context, params models.FilterParams) (int, error) {
	query := "SELECT COUNT(DISTINCT r.id) FROM recipes r"
	args := []interface{}{}
	argIndex := 1

	if len(params.Tags) > 0 || params.Search != "" {
		query += " LEFT JOIN recipe_tags rt ON r.id = rt.recipe_id LEFT JOIN tags t ON rt.tag_id = t.id"
	}

	if len(params.UserTags) > 0 || (params.Search != "" && params.UserID > 0) {
		query += " LEFT JOIN user_tags ut ON r.id = ut.recipe_id"
		if params.UserID > 0 {
			query += fmt.Sprintf(" AND ut.user_id = $%d", argIndex)
			args = append(args, params.UserID)
			argIndex++
		}
	}

	query += " WHERE 1=1"

	if params.Search != "" {
		searchPattern := "%" + strings.ToLower(params.Search) + "%"
		if params.UserID > 0 {
			query += fmt.Sprintf(" AND (LOWER(r.title) LIKE $%d OR LOWER(r.ingredients_md) LIKE $%d OR LOWER(r.instructions_md) LIKE $%d OR LOWER(t.name) LIKE $%d OR LOWER(ut.name) LIKE $%d)", argIndex, argIndex, argIndex, argIndex, argIndex)
		} else {
			query += fmt.Sprintf(" AND (LOWER(r.title) LIKE $%d OR LOWER(r.ingredients_md) LIKE $%d OR LOWER(r.instructions_md) LIKE $%d OR LOWER(t.name) LIKE $%d)", argIndex, argIndex, argIndex, argIndex)
		}
		args = append(args, searchPattern)
		argIndex++
	}

	for _, tagName := range params.Tags {
		normalizedTag := strings.ToLower(strings.TrimSpace(tagName))
		if normalizedTag == "" {
			continue
		}
		query += fmt.Sprintf(" AND r.id IN (SELECT rt2.recipe_id FROM recipe_tags rt2 INNER JOIN tags t2 ON rt2.tag_id = t2.id WHERE t2.name = $%d)", argIndex)
		args = append(args, normalizedTag)
		argIndex++
	}

	if params.UserID > 0 && len(params.UserTags) > 0 {
		for _, tagName := range params.UserTags {
			normalizedTag := strings.ToLower(strings.TrimSpace(tagName))
			if normalizedTag == "" {
				continue
			}
			query += fmt.Sprintf(" AND r.id IN (SELECT ut2.recipe_id FROM user_tags ut2 WHERE ut2.user_id = $%d AND ut2.name = $%d)", argIndex, argIndex+1)
			args = append(args, params.UserID, normalizedTag)
			argIndex += 2
		}
	}

	if params.CaloriesValue > 0 && params.CaloriesOp != "" {
		switch params.CaloriesOp {
		case "eq":
			query += fmt.Sprintf(" AND r.calories = $%d", argIndex)
		case "gt":
			query += fmt.Sprintf(" AND r.calories > $%d", argIndex)
		case "gte":
			query += fmt.Sprintf(" AND r.calories >= $%d", argIndex)
		case "lt":
			query += fmt.Sprintf(" AND r.calories < $%d", argIndex)
		case "lte":
			query += fmt.Sprintf(" AND r.calories <= $%d", argIndex)
		}
		args = append(args, params.CaloriesValue)
		argIndex++
	}

	if params.PrepTimeValue > 0 && params.PrepTimeOp != "" {
		switch params.PrepTimeOp {
		case "eq":
			query += fmt.Sprintf(" AND r.prep_time = $%d", argIndex)
		case "gt":
			query += fmt.Sprintf(" AND r.prep_time > $%d", argIndex)
		case "gte":
			query += fmt.Sprintf(" AND r.prep_time >= $%d", argIndex)
		case "lt":
			query += fmt.Sprintf(" AND r.prep_time < $%d", argIndex)
		case "lte":
			query += fmt.Sprintf(" AND r.prep_time <= $%d", argIndex)
		}
		args = append(args, params.PrepTimeValue)
		argIndex++
	}

	if params.CookTimeValue > 0 && params.CookTimeOp != "" {
		switch params.CookTimeOp {
		case "eq":
			query += fmt.Sprintf(" AND r.cook_time = $%d", argIndex)
		case "gt":
			query += fmt.Sprintf(" AND r.cook_time > $%d", argIndex)
		case "gte":
			query += fmt.Sprintf(" AND r.cook_time >= $%d", argIndex)
		case "lt":
			query += fmt.Sprintf(" AND r.cook_time < $%d", argIndex)
		case "lte":
			query += fmt.Sprintf(" AND r.cook_time <= $%d", argIndex)
		}
		args = append(args, params.CookTimeValue)
		argIndex++
	}

	if params.AuthorID > 0 {
		query += fmt.Sprintf(" AND r.author_id = $%d", argIndex)
		args = append(args, params.AuthorID)
	}

	var count int
	err := s.db.QueryRowContext(ctx, query, args...).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to count filtered recipes: %v", err)
	}

	return count, nil
}

func (s *RecipeStore) GetRandomID(ctx context.Context) (int, error) {
	var id int

	err := s.db.QueryRowContext(ctx, "SELECT id FROM recipes ORDER BY RANDOM() LIMIT 1").Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("failed to get random recipe: %v", err)
	}

	return id, nil
}

func (s *RecipeStore) SearchByTitle(ctx context.Context, query string, limit int) ([]models.RecipeSearchResult, error) {
	searchPattern := "%" + strings.ToLower(query) + "%"
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, title FROM recipes WHERE LOWER(title) LIKE $1 ORDER BY title LIMIT $2",
		searchPattern, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to search recipes: %v", err)
	}
	defer rows.Close()

	var results []models.RecipeSearchResult
	for rows.Next() {
		var r models.RecipeSearchResult
		if err := rows.Scan(&r.ID, &r.Title); err != nil {
			return nil, fmt.Errorf("failed to scan recipe search result: %v", err)
		}
		results = append(results, r)
	}

	return results, rows.Err()
}

func (s *RecipeStore) GetImageUpdatedAt(ctx context.Context, recipeID int) (time.Time, error) {
	var updatedAt time.Time
	err := s.db.QueryRowContext(ctx, "SELECT "+imageUpdatedAtExpr+" FROM recipes r WHERE r.id = $1 AND "+hasImageExpr, recipeID).Scan(&updatedAt)
	return updatedAt, err
}

func (s *RecipeStore) GetImage(ctx context.Context, recipeID int) (models.RecipeImage, error) {
	var image models.RecipeImage
	err := s.db.QueryRowContext(ctx, "SELECT r.image, "+imageUpdatedAtExpr+" FROM recipes r WHERE r.id = $1 AND "+hasImageExpr, recipeID).
		Scan(&image.Data, &image.UpdatedAt)
	return image, err
}

func (s *RecipeStore) GetThumbnail(ctx context.Context, recipeID int) (models.RecipeImage, error) {
	thumbnail, isGenerated, err := s.getStoredThumbnail(ctx, recipeID)
	if err != nil {
		return models.RecipeImage{}, err
	}
	if !isGenerated {
		return s.backfillThumbnail(ctx, recipeID)
	}
	if len(thumbnail.Data) == 0 {
		return s.GetImage(ctx, recipeID)
	}
	return thumbnail, nil
}

func (s *RecipeStore) getStoredThumbnail(ctx context.Context, recipeID int) (thumbnail models.RecipeImage, isGenerated bool, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT r.image_thumbnail, r.image_thumbnail IS NOT NULL, "+imageUpdatedAtExpr+" FROM recipes r WHERE r.id = $1 AND "+hasImageExpr, recipeID).
		Scan(&thumbnail.Data, &isGenerated, &thumbnail.UpdatedAt)
	return thumbnail, isGenerated, err
}

// backfillThumbnail generates and stores the thumbnail of an image that was
// stored before thumbnails were introduced.
func (s *RecipeStore) backfillThumbnail(ctx context.Context, recipeID int) (models.RecipeImage, error) {
	if err := s.acquireThumbnailSlot(ctx); err != nil {
		return models.RecipeImage{}, err
	}
	defer s.releaseThumbnailSlot()

	// Another request may have stored it while this one was waiting.
	thumbnail, isGenerated, err := s.getStoredThumbnail(ctx, recipeID)
	if err != nil {
		return models.RecipeImage{}, err
	}
	if isGenerated && len(thumbnail.Data) > 0 {
		return thumbnail, nil
	}

	original, err := s.GetImage(ctx, recipeID)
	if err != nil || isGenerated {
		return original, err
	}

	data := thumbnailOrEmpty(ctx, original.Data)

	// The version check keeps a concurrently uploaded image from getting the old thumbnail.
	_, err = s.db.ExecContext(context.WithoutCancel(ctx),
		"UPDATE recipes r SET image_thumbnail = $1 WHERE r.id = $2 AND r.image_thumbnail IS NULL AND "+imageUpdatedAtExpr+" = $3",
		data, recipeID, original.UpdatedAt)
	if err != nil {
		logging.AddError(ctx, err, "Failed to store generated thumbnail")
	}

	if len(data) == 0 {
		return original, nil
	}
	return models.RecipeImage{Data: data, UpdatedAt: original.UpdatedAt}, nil
}

func (s *RecipeStore) generateThumbnail(ctx context.Context, image []byte) ([]byte, error) {
	if err := s.acquireThumbnailSlot(ctx); err != nil {
		return nil, err
	}
	defer s.releaseThumbnailSlot()
	return thumbnailOrEmpty(ctx, image), nil
}

func (s *RecipeStore) acquireThumbnailSlot(ctx context.Context) error {
	select {
	case s.thumbnailSlot <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *RecipeStore) releaseThumbnailSlot() {
	<-s.thumbnailSlot
}

// thumbnailOrEmpty returns a non-nil empty slice if the original should be
// served instead, which is stored so that generation is not attempted again.
func thumbnailOrEmpty(ctx context.Context, image []byte) []byte {
	thumbnail, err := utils.GenerateThumbnail(image)
	if err != nil {
		logging.Add(ctx, "image.thumbnail_error", err.Error())
		return []byte{}
	}
	if len(thumbnail) >= len(image) {
		return []byte{}
	}
	return thumbnail
}
