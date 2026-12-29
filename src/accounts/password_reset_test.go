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

func TestService_RequestPasswordReset_SendsTokenOfWhichOnlyTheHashIsStored(t *testing.T) {
	var stored []accounts.PasswordResetToken
	service, notifier := newService(&fakes.AccountRepository{
		GetUserByEmailFunc: func(_ context.Context, email string) (accounts.User, error) {
			return accounts.User{ID: 42, Email: email, IsActive: true}, nil
		},
		InsertResetTokenFunc: func(_ context.Context, token accounts.PasswordResetToken) error {
			stored = append(stored, token)
			return nil
		},
	})
	notifier.err = errors.New("email service unavailable")

	service.RequestPasswordReset(context.Background(), "member@example.com")
	firstToken := notifier.resetToken
	if len(firstToken) != 64 {
		t.Errorf("expected a token with 64 characters, got %q", firstToken)
	}
	want := accounts.PasswordResetToken{UserID: 42, TokenHash: sha256Hex(firstToken), ExpiresAt: now.Add(24 * time.Hour)}
	if stored[0] != want {
		t.Errorf("expected stored token %+v, got %+v", want, stored[0])
	}

	service.RequestPasswordReset(context.Background(), "member@example.com")
	if notifier.resetToken == firstToken {
		t.Error("expected a different token for the second request")
	}
}

func TestService_RequestPasswordReset_DoesNothingWhenThereIsNoSuchUser(t *testing.T) {
	lookups := map[string]func(context.Context, string) (accounts.User, error){
		"unknown":        func(context.Context, string) (accounts.User, error) { return accounts.User{}, domain.ErrNotFound },
		"inactive":       func(context.Context, string) (accounts.User, error) { return accounts.User{ID: 1}, nil },
		"database error": func(context.Context, string) (accounts.User, error) { return accounts.User{}, errRepo },
	}
	for name, lookup := range lookups {
		t.Run(name, func(t *testing.T) {
			service, notifier := newService(&fakes.AccountRepository{
				GetUserByEmailFunc: lookup,
				InsertResetTokenFunc: func(context.Context, accounts.PasswordResetToken) error {
					t.Error("expected no token")
					return nil
				},
			})
			service.RequestPasswordReset(context.Background(), "nobody@example.com")
			if len(notifier.resetUsers) != 0 {
				t.Errorf("expected no emails, got %v", notifier.resetUsers)
			}
		})
	}
}

func TestService_RequestPasswordReset_SendsNothingWhenTokenCanNotBeStored(t *testing.T) {
	service, notifier := newService(&fakes.AccountRepository{
		GetUserByEmailFunc: func(context.Context, string) (accounts.User, error) {
			return accounts.User{ID: 42, IsActive: true}, nil
		},
		InsertResetTokenFunc: func(context.Context, accounts.PasswordResetToken) error { return errRepo },
	})
	service.RequestPasswordReset(context.Background(), "member@example.com")
	if len(notifier.resetUsers) != 0 {
		t.Error("expected no email")
	}
}

func TestService_CheckResetToken_OnlyAcceptsUnusedTokensThatHaveNotExpired(t *testing.T) {
	usedAt := now.Add(-time.Minute)
	tests := map[string]struct {
		token   accounts.PasswordResetToken
		repoErr error
		wantErr error
	}{
		"valid":          {token: accounts.PasswordResetToken{ExpiresAt: now.Add(time.Second)}},
		"expires now":    {token: accounts.PasswordResetToken{ExpiresAt: now}, wantErr: accounts.ErrInvalidResetToken},
		"expired":        {token: accounts.PasswordResetToken{ExpiresAt: now.Add(-time.Hour)}, wantErr: accounts.ErrInvalidResetToken},
		"used":           {token: accounts.PasswordResetToken{ExpiresAt: now.Add(time.Hour), UsedAt: &usedAt}, wantErr: accounts.ErrInvalidResetToken},
		"unknown":        {repoErr: domain.ErrNotFound, wantErr: accounts.ErrInvalidResetToken},
		"database error": {repoErr: errRepo, wantErr: errRepo},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			service, _ := newService(&fakes.AccountRepository{
				GetResetTokenFunc: func(_ context.Context, tokenHash string) (accounts.PasswordResetToken, error) {
					if tokenHash != sha256Hex("token") {
						t.Errorf("expected the hash of the token, got %q", tokenHash)
					}
					return tt.token, tt.repoErr
				},
			})
			if err := service.CheckResetToken(context.Background(), "token"); !errors.Is(err, tt.wantErr) {
				t.Errorf("expected %v, got %v", tt.wantErr, err)
			}
		})
	}
}

func TestService_ResetPassword_SetsPasswordAndEndsSessions(t *testing.T) {
	var passwordHash string
	var sessionsDeletedFor int
	service, _ := newService(&fakes.AccountRepository{
		ClaimValidResetTokenFunc: func(_ context.Context, tokenHash string, at time.Time) (int, error) {
			if tokenHash != sha256Hex("token") || !at.Equal(now) {
				t.Errorf("unexpected claim of %q at %v", tokenHash, at)
			}
			return 42, nil
		},
		SetPasswordHashFunc: func(_ context.Context, userID int, hash string) error {
			passwordHash = hash
			return nil
		},
		DeleteSessionsOfUserFunc: func(_ context.Context, userID int) error {
			sessionsDeletedFor = userID
			return nil
		},
	})

	userID, err := service.ResetPassword(context.Background(), "token", validPassword)

	if err != nil || userID != 42 || sessionsDeletedFor != 42 {
		t.Errorf("unexpected result: user %d, sessions deleted for %d (error: %v)", userID, sessionsDeletedFor, err)
	}
	if err := accounts.VerifyPassword(validPassword, passwordHash); err != nil {
		t.Errorf("expected the hash of the new password, got %q", passwordHash)
	}
}

func TestService_ResetPassword_ReturnsErrorWhenAnythingFails(t *testing.T) {
	claimed := func(context.Context, string, time.Time) (int, error) { return 42, nil }
	tests := map[string]struct {
		password string
		repo     *fakes.AccountRepository
		wantErr  error
	}{
		"weak password": {"weak", &fakes.AccountRepository{}, accounts.ErrPasswordTooShort},
		"invalid token": {validPassword, &fakes.AccountRepository{}, accounts.ErrInvalidResetToken},
		"claim fails": {validPassword, &fakes.AccountRepository{
			ClaimValidResetTokenFunc: func(context.Context, string, time.Time) (int, error) { return 0, errRepo },
		}, errRepo},
		"password update fails": {validPassword, &fakes.AccountRepository{
			ClaimValidResetTokenFunc: claimed,
			SetPasswordHashFunc:      func(context.Context, int, string) error { return errRepo },
		}, errRepo},
		"session deletion fails": {validPassword, &fakes.AccountRepository{
			ClaimValidResetTokenFunc: claimed,
			DeleteSessionsOfUserFunc: func(context.Context, int) error { return errRepo },
		}, errRepo},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			service, _ := newService(tt.repo)
			if userID, err := service.ResetPassword(context.Background(), "token", tt.password); !errors.Is(err, tt.wantErr) || userID != 0 {
				t.Errorf("expected %v, got user %d (error: %v)", tt.wantErr, userID, err)
			}
		})
	}
}
