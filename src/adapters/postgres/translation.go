package postgres

import (
	"context"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

const translationColumns = "tr.recipe_id, tr.language, tr.title, tr.description, tr.ingredients_md, tr.instructions_md, tr.source_fingerprint, tr.is_edited, tr.updated_at"

func scanTranslation(row scanner) (recipes.Translation, error) {
	var t recipes.Translation
	err := row.Scan(&t.RecipeID, &t.Language, &t.Title, &t.Description, &t.IngredientsMD, &t.InstructionsMD, &t.SourceFingerprint, &t.IsEdited, &t.UpdatedAt)
	return t, err
}

func (r *RecipeRepository) SetRecipeLanguage(ctx context.Context, recipeID int, language domain.Language) error {
	_, err := r.ExecContext(ctx, "UPDATE recipes SET language = NULLIF($2, '') WHERE id = $1", recipeID, language)
	return err
}

func (r *RecipeRepository) GetTranslations(ctx context.Context, recipeID int) ([]recipes.Translation, error) {
	return queryAll(ctx, r, "translations", scanTranslation,
		"SELECT "+translationColumns+" FROM recipe_translations tr WHERE tr.recipe_id = $1", recipeID)
}

func (r *RecipeRepository) GetEditedTranslationsByAuthor(ctx context.Context, authorID int) ([]recipes.Translation, error) {
	return queryAll(ctx, r, "edited translations", scanTranslation,
		"SELECT "+translationColumns+" FROM recipe_translations tr JOIN recipes r ON r.id = tr.recipe_id WHERE r.author_id = $1 AND tr.is_edited ORDER BY tr.recipe_id, tr.language", authorID)
}

func (r *RecipeRepository) SaveTranslation(ctx context.Context, t recipes.Translation) error {
	_, err := r.ExecContext(ctx, `
		INSERT INTO recipe_translations (recipe_id, language, title, description, ingredients_md, instructions_md, source_fingerprint, is_edited, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (recipe_id, language) DO UPDATE SET
			title = EXCLUDED.title, description = EXCLUDED.description, ingredients_md = EXCLUDED.ingredients_md, instructions_md = EXCLUDED.instructions_md,
			source_fingerprint = EXCLUDED.source_fingerprint, is_edited = EXCLUDED.is_edited, updated_at = EXCLUDED.updated_at`,
		t.RecipeID, t.Language, t.Title, t.Description, t.IngredientsMD, t.InstructionsMD, t.SourceFingerprint, t.IsEdited, t.UpdatedAt)
	return err
}

func (r *RecipeRepository) DeleteTranslation(ctx context.Context, recipeID int, language domain.Language) error {
	_, err := r.ExecContext(ctx, "DELETE FROM recipe_translations WHERE recipe_id = $1 AND language = $2", recipeID, language)
	return err
}

const translationJobColumns = "recipe_id, language, status, attempt_count, retry_after, updated_at"

func scanTranslationJob(row scanner) (recipes.TranslationJob, error) {
	var job recipes.TranslationJob
	err := row.Scan(&job.RecipeID, &job.Language, &job.Status, &job.AttemptCount, &job.RetryAfter, &job.UpdatedAt)
	return job, notFoundOr(err)
}

func (r *RecipeRepository) GetTranslationJobs(ctx context.Context, recipeID int) ([]recipes.TranslationJob, error) {
	return queryAll(ctx, r, "translation jobs", scanTranslationJob,
		"SELECT "+translationJobColumns+" FROM translation_jobs WHERE recipe_id = $1", recipeID)
}

func (r *RecipeRepository) SaveTranslationJob(ctx context.Context, job recipes.TranslationJob) error {
	_, err := r.ExecContext(ctx, `
		INSERT INTO translation_jobs (`+translationJobColumns+`) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (recipe_id, language) DO UPDATE SET
			status = EXCLUDED.status, attempt_count = EXCLUDED.attempt_count, retry_after = EXCLUDED.retry_after, updated_at = EXCLUDED.updated_at`,
		job.RecipeID, job.Language, job.Status, job.AttemptCount, job.RetryAfter, job.UpdatedAt)
	return err
}

func (r *RecipeRepository) ClaimTranslationJob(ctx context.Context, now, staleBefore time.Time) (recipes.TranslationJob, error) {
	return scanTranslationJob(r.QueryRowContext(ctx, `
		UPDATE translation_jobs SET status = $3, attempt_count = attempt_count + 1, retry_after = NULL, updated_at = $1
		WHERE (recipe_id, language) = (
			SELECT recipe_id, language FROM translation_jobs
			WHERE (status = $4 AND (retry_after IS NULL OR retry_after <= $1)) OR (status = $3 AND updated_at < $2)
			ORDER BY updated_at LIMIT 1
			FOR UPDATE SKIP LOCKED
		)
		RETURNING `+translationJobColumns,
		now, staleBefore, recipes.TranslationJobProcessing, recipes.TranslationJobPending))
}

const isClaimedTranslationJob = " WHERE recipe_id = $1 AND language = $2 AND status = $3 AND updated_at = $4"

func (r *RecipeRepository) UpdateClaimedTranslationJob(ctx context.Context, claimed, updated recipes.TranslationJob) error {
	_, err := r.ExecContext(ctx, "UPDATE translation_jobs SET status = $5, attempt_count = $6, retry_after = $7, updated_at = $8"+isClaimedTranslationJob,
		claimed.RecipeID, claimed.Language, claimed.Status, claimed.UpdatedAt, updated.Status, updated.AttemptCount, updated.RetryAfter, updated.UpdatedAt)
	return err
}

func (r *RecipeRepository) DeleteClaimedTranslationJob(ctx context.Context, claimed recipes.TranslationJob) (bool, error) {
	count, err := r.execCounting(ctx, "DELETE FROM translation_jobs"+isClaimedTranslationJob,
		claimed.RecipeID, claimed.Language, claimed.Status, claimed.UpdatedAt)
	return count > 0, err
}

func (r *RecipeRepository) DeleteTranslationJob(ctx context.Context, recipeID int, language domain.Language) error {
	_, err := r.ExecContext(ctx, "DELETE FROM translation_jobs WHERE recipe_id = $1 AND language = $2", recipeID, language)
	return err
}
