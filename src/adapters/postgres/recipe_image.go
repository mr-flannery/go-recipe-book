package postgres

import (
	"context"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

// Images that were stored before the version column existed have the creation time as version.
const imageUpdatedAtExpr = "COALESCE(r.image_updated_at, r.created_at, 'epoch')"

// Recipes without an image can have an empty image instead of NULL.
// octet_length does not need to read the image itself.
const hasImageExpr = "COALESCE(octet_length(r.image), 0) > 0"

const nullableImageUpdatedAtExpr = "CASE WHEN " + hasImageExpr + " THEN " + imageUpdatedAtExpr + " END"

func (r *RecipeRepository) GetImageUpdatedAt(ctx context.Context, recipeID int) (time.Time, error) {
	updatedAt, err := scanValue[time.Time](r.QueryRowContext(ctx, "SELECT "+imageUpdatedAtExpr+" FROM recipes r WHERE r.id = $1 AND "+hasImageExpr, recipeID))
	return updatedAt, notFoundOr(err)
}

func (r *RecipeRepository) GetImage(ctx context.Context, recipeID int) (recipes.RecipeImage, error) {
	var image recipes.RecipeImage
	err := r.QueryRowContext(ctx, "SELECT r.image, "+imageUpdatedAtExpr+" FROM recipes r WHERE r.id = $1 AND "+hasImageExpr, recipeID).
		Scan(&image.Data, &image.UpdatedAt)
	return image, notFoundOr(err)
}

func (r *RecipeRepository) GetThumbnail(ctx context.Context, recipeID int) (recipes.Thumbnail, error) {
	var thumbnail recipes.Thumbnail
	err := r.QueryRowContext(ctx, "SELECT r.image_thumbnail, r.image_thumbnail IS NOT NULL, "+imageUpdatedAtExpr+" FROM recipes r WHERE r.id = $1 AND "+hasImageExpr, recipeID).
		Scan(&thumbnail.Data, &thumbnail.IsGenerated, &thumbnail.UpdatedAt)
	return thumbnail, notFoundOr(err)
}

func (r *RecipeRepository) SetImage(ctx context.Context, recipeID int, image, thumbnail []byte, updatedAt time.Time) error {
	_, err := r.ExecContext(ctx, "UPDATE recipes SET image = $2, image_thumbnail = $3, image_updated_at = $4 WHERE id = $1", recipeID, image, thumbnail, updatedAt)
	return err
}

func (r *RecipeRepository) DeleteImage(ctx context.Context, recipeID int) error {
	_, err := r.ExecContext(ctx, "UPDATE recipes SET image = NULL, image_thumbnail = NULL, image_updated_at = NULL WHERE id = $1", recipeID)
	return err
}

func (r *RecipeRepository) SetMissingThumbnail(ctx context.Context, recipeID int, thumbnail []byte, imageUpdatedAt time.Time) error {
	_, err := r.ExecContext(ctx,
		"UPDATE recipes r SET image_thumbnail = $1 WHERE r.id = $2 AND r.image_thumbnail IS NULL AND "+imageUpdatedAtExpr+" = $3",
		thumbnail, recipeID, imageUpdatedAt)
	return err
}
