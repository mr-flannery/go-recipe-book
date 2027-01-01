package postgres

import (
	"context"
	"fmt"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

func (r *AccountRepository) GetPreferences(ctx context.Context, userID int) (accounts.Preferences, error) {
	query := "SELECT user_id, page_size, COALESCE(view_mode, ''), COALESCE(theme, ''), show_metric, show_imperial FROM user_preferences WHERE user_id = $1"
	var preferences accounts.Preferences
	err := r.QueryRowContext(ctx, query, userID).Scan(
		&preferences.UserID, &preferences.PageSize, &preferences.ViewMode, &preferences.Theme, &preferences.Units.Metric, &preferences.Units.Imperial)
	if err != nil {
		return accounts.Preferences{}, fmt.Errorf("failed to get preferences: %w", notFoundOr(err))
	}
	return preferences, nil
}

func (r *AccountRepository) InsertPreferencesIfMissing(ctx context.Context, preferences accounts.Preferences) error {
	query := `
		INSERT INTO user_preferences (user_id, page_size, view_mode, theme)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (user_id) DO NOTHING`
	_, err := r.ExecContext(ctx, query, preferences.UserID, preferences.PageSize, preferences.ViewMode, preferences.Theme)
	if err != nil {
		return fmt.Errorf("failed to insert preferences: %w", err)
	}
	return nil
}

func (r *AccountRepository) SetPageSize(ctx context.Context, userID, pageSize int) error {
	return r.changeOne(ctx, "update page size",
		"UPDATE user_preferences SET page_size = $1, updated_at = NOW() WHERE user_id = $2", pageSize, userID)
}

func (r *AccountRepository) SetViewMode(ctx context.Context, userID int, viewMode string) error {
	return r.changeOne(ctx, "update view mode",
		"UPDATE user_preferences SET view_mode = $1, updated_at = NOW() WHERE user_id = $2", viewMode, userID)
}

func (r *AccountRepository) SetTheme(ctx context.Context, userID int, theme string) error {
	return r.changeOne(ctx, "update theme",
		"UPDATE user_preferences SET theme = $1, updated_at = NOW() WHERE user_id = $2", theme, userID)
}

func (r *AccountRepository) SetUnits(ctx context.Context, userID int, units recipes.UnitSystems) error {
	return r.changeOne(ctx, "update units",
		"UPDATE user_preferences SET show_metric = $1, show_imperial = $2, updated_at = NOW() WHERE user_id = $3", units.Metric, units.Imperial, userID)
}
