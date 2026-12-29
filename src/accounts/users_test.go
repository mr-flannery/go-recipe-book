package accounts_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/domain"
)

func TestService_DeleteOwnAccount_ChecksEverythingBeforeDeleting(t *testing.T) {
	activeMember := accounts.User{ID: 1, Username: "member", PasswordHash: hashPassword(t, validPassword), IsActive: true}
	inactiveMember := activeMember
	inactiveMember.IsActive = false

	tests := map[string]struct {
		actor                  domain.Actor
		user                   accounts.User
		password, confirmation string
		wantErr                error
		wantMessage            string
		wantLookup             bool
	}{
		"confirmed":         {actor: member, user: activeMember, password: validPassword, confirmation: "DELETE"},
		"visitor":           {actor: visitor, user: activeMember, password: validPassword, confirmation: "DELETE", wantErr: domain.ErrForbidden},
		"admin":             {actor: domain.Actor{UserID: 1, IsAdmin: true}, user: activeMember, wantErr: domain.ErrForbidden, wantMessage: "Admin accounts cannot be deleted through self-service. Please contact another administrator."},
		"not confirmed":     {actor: member, user: activeMember, password: validPassword, wantErr: domain.ErrInvalid, wantMessage: "Please type DELETE to confirm account deletion."},
		"wrongly confirmed": {actor: member, user: activeMember, password: validPassword, confirmation: "delete", wantErr: domain.ErrInvalid, wantMessage: "Please type DELETE to confirm account deletion."},
		"wrong password":    {actor: member, user: activeMember, password: "WrongPassword123!", confirmation: "DELETE", wantErr: domain.ErrInvalid, wantMessage: "Incorrect password. Please try again."},
		"unknown user":      {actor: member, password: validPassword, confirmation: "DELETE", wantErr: domain.ErrNotFound, wantLookup: true},
		"inactive user":     {actor: member, user: inactiveMember, password: validPassword, confirmation: "DELETE", wantErr: domain.ErrNotFound, wantLookup: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var deleted int
			service, _ := newService(&fakes.AccountRepository{
				GetUserFunc: returnsUser(tt.user),
				DeleteUserFunc: func(_ context.Context, id int) error {
					deleted = id
					return nil
				},
			})

			user, err := service.DeleteOwnAccount(context.Background(), tt.actor, tt.password, tt.confirmation)

			if !errors.Is(err, tt.wantErr) || isLookupError(err) != tt.wantLookup {
				t.Errorf("expected error %v, got %v", tt.wantErr, err)
			}
			if tt.wantMessage != "" && err.Error() != tt.wantMessage {
				t.Errorf("expected message %q, got %q", tt.wantMessage, err)
			}
			if wasDeleted := deleted == 1; wasDeleted != (tt.wantErr == nil) {
				t.Errorf("unexpected deletion of user %d", deleted)
			}
			if tt.wantErr == nil && user.Username != "member" {
				t.Errorf("expected the deleted user, got %+v", user)
			}
		})
	}
}

func TestService_DeleteOwnAccount_CountsAsLogin(t *testing.T) {
	var lastLogin time.Time
	service, _ := newService(&fakes.AccountRepository{
		GetUserFunc: returnsUser(accounts.User{ID: 1, PasswordHash: hashPassword(t, validPassword), IsActive: true}),
		SetLastLoginFunc: func(_ context.Context, _ int, at time.Time) error {
			lastLogin = at
			return nil
		},
		DeleteUserFunc: func(context.Context, int) error { return errRepo },
	})
	if _, err := service.DeleteOwnAccount(context.Background(), member, validPassword, "DELETE"); !errors.Is(err, errRepo) || isLookupError(err) {
		t.Errorf("expected the repository's error, got %v", err)
	}
	if !lastLogin.Equal(now) {
		t.Errorf("expected last login %v, got %v", now, lastLogin)
	}
}

func TestService_DeleteUser_ProtectsAdmins(t *testing.T) {
	tests := map[string]struct {
		actor       domain.Actor
		user        accounts.User
		userID      int
		wantErr     error
		wantMessage string
		wantLookup  bool
	}{
		"member":           {actor: admin, user: accounts.User{ID: 2, IsActive: true}, userID: 2},
		"not an admin":     {actor: member, user: accounts.User{ID: 2, IsActive: true}, userID: 2, wantErr: domain.ErrForbidden},
		"visitor":          {actor: visitor, user: accounts.User{ID: 2, IsActive: true}, userID: 2, wantErr: domain.ErrForbidden},
		"themselves":       {actor: admin, user: accounts.User{ID: 9, IsActive: true, IsAdmin: true}, userID: 9, wantErr: domain.ErrForbidden, wantMessage: "Cannot delete your own account"},
		"another admin":    {actor: admin, user: accounts.User{ID: 2, IsActive: true, IsAdmin: true}, userID: 2, wantErr: domain.ErrForbidden, wantMessage: "Cannot delete admin users"},
		"unknown user":     {actor: admin, userID: 2, wantErr: domain.ErrNotFound, wantLookup: true},
		"deactivated user": {actor: admin, user: accounts.User{ID: 2}, userID: 2, wantErr: domain.ErrNotFound, wantLookup: true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var deleted int
			service, _ := newService(&fakes.AccountRepository{
				GetUserFunc: returnsUser(tt.user),
				DeleteUserFunc: func(_ context.Context, id int) error {
					deleted = id
					return nil
				},
			})

			_, err := service.DeleteUser(context.Background(), tt.actor, tt.userID)

			if !errors.Is(err, tt.wantErr) || isLookupError(err) != tt.wantLookup {
				t.Errorf("expected error %v, got %v", tt.wantErr, err)
			}
			if tt.wantMessage != "" && err.Error() != tt.wantMessage {
				t.Errorf("expected message %q, got %q", tt.wantMessage, err)
			}
			if wasDeleted := deleted == tt.userID; wasDeleted != (tt.wantErr == nil) {
				t.Errorf("unexpected deletion of user %d", deleted)
			}
		})
	}
}

func TestService_ListUsers_IsOnlyForAdmins(t *testing.T) {
	service, _ := newService(&fakes.AccountRepository{
		ListUsersFunc: func(context.Context) ([]accounts.User, error) { return []accounts.User{{ID: 1}}, nil },
	})
	if users, err := service.ListUsers(context.Background(), admin); err != nil || len(users) != 1 {
		t.Errorf("expected one user, got %v (error: %v)", users, err)
	}
	if _, err := service.ListUsers(context.Background(), member); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("expected ErrForbidden for a member, got %v", err)
	}
}

func TestService_DeleteUser_KeepsUserWhenContentCannotBeOrphaned(t *testing.T) {
	service, _ := newService(&fakes.AccountRepository{
		GetUserFunc:       returnsUser(accounts.User{ID: 2, IsActive: true}),
		OrphanContentFunc: func(context.Context, int) error { return errRepo },
		DeleteUserFunc: func(context.Context, int) error {
			t.Error("user should not be deleted")
			return nil
		},
	})
	if _, err := service.DeleteUser(context.Background(), admin, 2); !errors.Is(err, errRepo) {
		t.Errorf("expected the repository's error, got %v", err)
	}
}
