package accounts

import (
	"context"
	"errors"
	"slices"

	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

type Preferences struct {
	UserID   int
	PageSize int
	ViewMode string
	Theme    string
	// Units are those that quantities in recipes are converted to.
	Units recipes.UnitSystems
}

const (
	DefaultPageSize = 20
	MaxPageSize     = 100
	// minSavedPageSize doesn't apply to a page size that is only requested for one list.
	minSavedPageSize = 10

	ViewModeGrid    = "grid"
	ViewModeList    = "list"
	DefaultViewMode = ViewModeGrid

	ThemeEditorial   = "editorial"
	ThemeNightowl    = "nightowl"
	ThemeBistro      = "bistro"
	ThemeSpeakeasy   = "speakeasy"
	ThemePizzeriaV3  = "pizzeria-v3"
	ThemePizzeriaV4  = "pizzeria-v4"
	ThemePizzeriaV8  = "pizzeria-v8"
	ThemePizzeriaV9  = "pizzeria-v9"
	ThemePizzeriaV10 = "pizzeria-v10"
	DefaultTheme     = ThemeEditorial
)

type Theme struct {
	ID          string
	Name        string
	Description string
}

var AvailableThemes = []Theme{
	{ID: ThemeEditorial, Name: "Editorial", Description: "Clean, magazine-inspired design"},
	{ID: ThemeNightowl, Name: "Night Owl Cafe", Description: "Dark theme with amber glow for late-night cooking"},
	{ID: ThemeBistro, Name: "Parisian Bistro", Description: "Classic French elegance in black, white, and gold"},
	{ID: ThemeSpeakeasy, Name: "Art Deco Speakeasy", Description: "1920s glamour with geometric gold and deep black"},
	{ID: ThemePizzeriaV3, Name: "Forest Greens", Description: "Natural green hues with low contrast"},
	{ID: ThemePizzeriaV4, Name: "Sunset Orange", Description: "Warm orange glow with medium contrast"},
	{ID: ThemePizzeriaV8, Name: "Midnight Blue", Description: "Dark mode with cool blue accents"},
	{ID: ThemePizzeriaV9, Name: "Terracotta", Description: "Warm Mediterranean earth tones"},
	{ID: ThemePizzeriaV10, Name: "Lemon Zest", Description: "Bright and cheerful yellow accents"},
}

func DefaultPreferences(userID int) Preferences {
	return Preferences{
		UserID:   userID,
		PageSize: DefaultPageSize,
		ViewMode: DefaultViewMode,
		Theme:    DefaultTheme,
	}
}

func IsViewMode(viewMode string) bool {
	return viewMode == ViewModeGrid || viewMode == ViewModeList
}

// GetPreferences returns the defaults for everything the user hasn't chosen.
func (s *Service) GetPreferences(ctx context.Context, userID int) (Preferences, error) {
	defaults := DefaultPreferences(userID)
	preferences, err := s.Repo.GetPreferences(ctx, userID)
	if errors.Is(err, domain.ErrNotFound) {
		return defaults, nil
	}
	if err != nil {
		return Preferences{}, err
	}
	if preferences.ViewMode == "" {
		preferences.ViewMode = defaults.ViewMode
	}
	if preferences.Theme == "" {
		preferences.Theme = defaults.Theme
	}
	return preferences, nil
}

func (s *Service) SavePageSize(ctx context.Context, actor domain.Actor, pageSize int) error {
	if pageSize < minSavedPageSize || pageSize > MaxPageSize {
		return domain.Invalid("Invalid page size")
	}
	return s.savePreference(ctx, actor, func(tx Repository) error {
		return tx.SetPageSize(ctx, actor.UserID, pageSize)
	})
}

func (s *Service) SaveViewMode(ctx context.Context, actor domain.Actor, viewMode string) error {
	if !IsViewMode(viewMode) {
		return domain.Invalid("Invalid view mode")
	}
	return s.savePreference(ctx, actor, func(tx Repository) error {
		return tx.SetViewMode(ctx, actor.UserID, viewMode)
	})
}

func (s *Service) SaveTheme(ctx context.Context, actor domain.Actor, theme string) error {
	isAvailable := slices.ContainsFunc(AvailableThemes, func(t Theme) bool { return t.ID == theme })
	if !isAvailable {
		return domain.Invalid("Invalid theme selection.")
	}
	return s.savePreference(ctx, actor, func(tx Repository) error {
		return tx.SetTheme(ctx, actor.UserID, theme)
	})
}

func (s *Service) SaveUnits(ctx context.Context, actor domain.Actor, units recipes.UnitSystems) error {
	return s.savePreference(ctx, actor, func(tx Repository) error {
		return tx.SetUnits(ctx, actor.UserID, units)
	})
}

func (s *Service) savePreference(ctx context.Context, actor domain.Actor, set func(tx Repository) error) error {
	if actor.IsAnonymous() {
		return domain.ErrForbidden
	}
	return s.Repo.Atomically(ctx, func(tx Repository) error {
		if err := tx.InsertPreferencesIfMissing(ctx, DefaultPreferences(actor.UserID)); err != nil {
			return err
		}
		return set(tx)
	})
}
