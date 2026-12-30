package accounts_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
)

var testerAPIKey = "rb_" + strings.Repeat("a", 64)

func TestService_EnsureTesterExists_CreatesNothingWhenItIsNotAllowed(t *testing.T) {
	admin := accounts.User{ID: 1, Username: "boss"}
	tests := map[string]struct {
		users            []accounts.User
		listErr          error
		password, apiKey string
		wantErr          error
		wantAnyErr       bool
	}{
		"other users exist":   {users: []accounts.User{admin, {ID: 2, Username: "anna"}}, password: validPassword, apiKey: testerAPIKey, wantErr: accounts.ErrNotTestDatabase},
		"tester exists":       {users: []accounts.User{admin, {ID: 2, Username: "anna"}, {ID: 3, Username: "tester"}}, password: validPassword, apiKey: testerAPIKey},
		"listing users fails": {listErr: errRepo, password: validPassword, apiKey: testerAPIKey, wantErr: errRepo},
		"password is weak":    {users: []accounts.User{admin}, password: "tester", apiKey: testerAPIKey, wantErr: accounts.ErrPasswordTooShort},
		"API key is missing":  {users: []accounts.User{admin}, password: validPassword, wantAnyErr: true},
		"API key is short":    {users: []accounts.User{admin}, password: validPassword, apiKey: "rb_test", wantAnyErr: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			service, _ := newService(&fakes.AccountRepository{
				ListUsersFunc: func(context.Context) ([]accounts.User, error) { return tt.users, tt.listErr },
				InsertUserFunc: func(context.Context, accounts.User) error {
					t.Error("expected no new user")
					return nil
				},
				InsertAPIKeyFunc: func(context.Context, accounts.APIKey) error {
					t.Error("expected no new API key")
					return nil
				},
			})
			err := service.EnsureTesterExists(context.Background(), tt.password, tt.apiKey)
			if tt.wantAnyErr {
				if err == nil {
					t.Error("expected an error")
				}
			} else if !errors.Is(err, tt.wantErr) {
				t.Errorf("expected error %v, got %v", tt.wantErr, err)
			}
		})
	}
}
