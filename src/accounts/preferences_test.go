package accounts_test

import (
	"context"
	"errors"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/domain"
)

func TestService_GetPreferences_FillsInDefaults(t *testing.T) {
	defaults := accounts.Preferences{UserID: 1, PageSize: 20, ViewMode: "grid", Theme: "editorial"}
	chosen := accounts.Preferences{UserID: 1, PageSize: 50, ViewMode: "list", Theme: "bistro"}
	tests := map[string]struct {
		stored  accounts.Preferences
		repoErr error
		want    accounts.Preferences
		wantErr error
	}{
		"nothing saved":  {repoErr: domain.ErrNotFound, want: defaults},
		"all chosen":     {stored: chosen, want: chosen},
		"only page size": {stored: accounts.Preferences{UserID: 1, PageSize: 50}, want: accounts.Preferences{UserID: 1, PageSize: 50, ViewMode: "grid", Theme: "editorial"}},
		"database error": {repoErr: errRepo, wantErr: errRepo},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			service, _ := newService(&fakes.AccountRepository{
				GetPreferencesFunc: func(context.Context, int) (accounts.Preferences, error) { return tt.stored, tt.repoErr },
			})
			got, err := service.GetPreferences(context.Background(), 1)
			if !errors.Is(err, tt.wantErr) || got != tt.want {
				t.Errorf("expected %+v, got %+v (error: %v)", tt.want, got, err)
			}
		})
	}
}

func TestService_SavePreferences_OnlyAcceptsKnownValues(t *testing.T) {
	savePageSize := func(size int) func(*accounts.Service, domain.Actor) error {
		return func(s *accounts.Service, actor domain.Actor) error {
			return s.SavePageSize(context.Background(), actor, size)
		}
	}
	saveViewMode := func(viewMode string) func(*accounts.Service, domain.Actor) error {
		return func(s *accounts.Service, actor domain.Actor) error {
			return s.SaveViewMode(context.Background(), actor, viewMode)
		}
	}
	saveTheme := func(theme string) func(*accounts.Service, domain.Actor) error {
		return func(s *accounts.Service, actor domain.Actor) error {
			return s.SaveTheme(context.Background(), actor, theme)
		}
	}
	tests := map[string]struct {
		save        func(*accounts.Service, domain.Actor) error
		wantSaved   any
		wantMessage string
	}{
		"smallest page size":  {save: savePageSize(10), wantSaved: 10},
		"largest page size":   {save: savePageSize(100), wantSaved: 100},
		"page size too small": {save: savePageSize(9), wantMessage: "Invalid page size"},
		"page size too large": {save: savePageSize(101), wantMessage: "Invalid page size"},
		"grid":                {save: saveViewMode("grid"), wantSaved: "grid"},
		"list":                {save: saveViewMode("list"), wantSaved: "list"},
		"unknown view mode":   {save: saveViewMode("table"), wantMessage: "Invalid view mode"},
		"theme":               {save: saveTheme("bistro"), wantSaved: "bistro"},
		"unknown theme":       {save: saveTheme("neon"), wantMessage: "Invalid theme selection."},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var saved any
			var inserted accounts.Preferences
			service, _ := newService(&fakes.AccountRepository{
				InsertPreferencesIfMissingFunc: func(_ context.Context, preferences accounts.Preferences) error {
					inserted = preferences
					return nil
				},
				SetPageSizeFunc: func(_ context.Context, _, pageSize int) error { saved = pageSize; return nil },
				SetViewModeFunc: func(_ context.Context, _ int, viewMode string) error { saved = viewMode; return nil },
				SetThemeFunc:    func(_ context.Context, _ int, theme string) error { saved = theme; return nil },
			})

			err := tt.save(service, member)

			if saved != tt.wantSaved {
				t.Errorf("expected %v to be saved, got %v", tt.wantSaved, saved)
			}
			if tt.wantMessage == "" {
				if err != nil || inserted != accounts.DefaultPreferences(1) {
					t.Errorf("expected defaults for the other settings, got %+v (error: %v)", inserted, err)
				}
				if err := tt.save(service, visitor); !errors.Is(err, domain.ErrForbidden) {
					t.Errorf("expected ErrForbidden for a visitor, got %v", err)
				}
			} else if !errors.Is(err, domain.ErrInvalid) || err.Error() != tt.wantMessage {
				t.Errorf("expected message %q, got %v", tt.wantMessage, err)
			}
		})
	}
}
