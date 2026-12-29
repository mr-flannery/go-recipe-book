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

// repositoryWithLogin knows one user, who has validPassword.
func repositoryWithLogin(t *testing.T, isActive bool) *fakes.AccountRepository {
	t.Helper()
	hash := hashPassword(t, validPassword)
	return &fakes.AccountRepository{
		GetUserByEmailFunc: func(_ context.Context, email string) (accounts.User, error) {
			if email != "member@example.com" {
				return accounts.User{}, domain.ErrNotFound
			}
			return accounts.User{ID: 1, Email: email, PasswordHash: hash, IsActive: isActive}, nil
		},
	}
}

func TestService_Login_StoresSessionWhenCredentialsAreValid(t *testing.T) {
	repo := repositoryWithLogin(t, true)
	var stored accounts.Session
	repo.InsertSessionFunc = func(_ context.Context, session accounts.Session) error {
		stored = session
		return nil
	}
	var lastLogin time.Time
	repo.SetLastLoginFunc = func(_ context.Context, _ int, at time.Time) error {
		lastLogin = at
		return nil
	}
	service, _ := newService(repo)

	session, err := service.Login(context.Background(), accounts.LoginAttempt{
		Email: "member@example.com", Password: validPassword, IPAddress: "192.168.1.1", UserAgent: "Mozilla/5.0",
	})

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	want := accounts.Session{
		ID: session.ID, UserID: 1, CreatedAt: now, ExpiresAt: now.Add(24 * time.Hour), IPAddress: "192.168.1.1", UserAgent: "Mozilla/5.0",
	}
	if session != want || stored != want {
		t.Errorf("expected session %+v, got %+v and stored %+v", want, session, stored)
	}
	if len(session.ID) != 64 {
		t.Errorf("expected a session ID with 64 characters, got %q", session.ID)
	}
	if !lastLogin.Equal(now) {
		t.Errorf("expected last login %v, got %v", now, lastLogin)
	}
}

func TestService_Login_ReturnsSameErrorForAllWrongCredentials(t *testing.T) {
	tests := map[string]struct {
		isActive        bool
		email, password string
	}{
		"unknown email":  {true, "other@example.com", validPassword},
		"wrong password": {true, "member@example.com", "WrongPassword123!"},
		"inactive user":  {false, "member@example.com", validPassword},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			repo := repositoryWithLogin(t, tt.isActive)
			repo.InsertSessionFunc = func(context.Context, accounts.Session) error {
				t.Error("expected no session")
				return nil
			}
			service, _ := newService(repo)

			_, err := service.Login(context.Background(), accounts.LoginAttempt{Email: tt.email, Password: tt.password})

			if !errors.Is(err, accounts.ErrInvalidCredentials) {
				t.Errorf("expected ErrInvalidCredentials, got %v", err)
			}
		})
	}
}

func TestService_Login_ChecksAPasswordEvenWhenThereIsNoActiveUser(t *testing.T) {
	loginDuration := func(email string, isActive bool) time.Duration {
		service, _ := newService(repositoryWithLogin(t, isActive))
		start := time.Now()
		service.Login(context.Background(), accounts.LoginAttempt{Email: email, Password: "WrongPassword123!"})
		return time.Since(start)
	}
	// Without a check, the login takes less than a thousandth of the time.
	minimum := loginDuration("member@example.com", true) / 20

	if got := loginDuration("other@example.com", true); got < minimum {
		t.Errorf("unknown email: expected at least %v, took %v", minimum, got)
	}
	if got := loginDuration("member@example.com", false); got < minimum {
		t.Errorf("inactive user: expected at least %v, took %v", minimum, got)
	}
}

func TestService_Login_DoesNotBlameCredentialsWhenRepositoryFails(t *testing.T) {
	breakRepository := map[string]func(repo *fakes.AccountRepository){
		"user lookup": func(repo *fakes.AccountRepository) {
			repo.GetUserByEmailFunc = func(context.Context, string) (accounts.User, error) { return accounts.User{}, errRepo }
		},
		"session": func(repo *fakes.AccountRepository) {
			repo.InsertSessionFunc = func(context.Context, accounts.Session) error { return errRepo }
		},
	}
	for name, breakIt := range breakRepository {
		t.Run(name, func(t *testing.T) {
			repo := repositoryWithLogin(t, true)
			breakIt(repo)
			service, _ := newService(repo)

			_, err := service.Login(context.Background(), accounts.LoginAttempt{Email: "member@example.com", Password: validPassword})

			if !errors.Is(err, errRepo) || errors.Is(err, accounts.ErrInvalidCredentials) {
				t.Errorf("expected the repository's error, got %v", err)
			}
		})
	}
}

func TestService_Login_SucceedsWhenLastLoginCanNotBeStored(t *testing.T) {
	repo := repositoryWithLogin(t, true)
	repo.SetLastLoginFunc = func(context.Context, int, time.Time) error { return errRepo }
	service, _ := newService(repo)

	if _, err := service.Login(context.Background(), accounts.LoginAttempt{Email: "member@example.com", Password: validPassword}); err != nil {
		t.Errorf("expected no error, got %v", err)
	}
}

func TestService_Logout_DeletesSession(t *testing.T) {
	var deleted string
	service, _ := newService(&fakes.AccountRepository{
		DeleteSessionFunc: func(_ context.Context, id string) error {
			deleted = id
			return nil
		},
	})
	if err := service.Logout(context.Background(), "session"); err != nil || deleted != "session" {
		t.Errorf("expected session to be deleted, got %q (error: %v)", deleted, err)
	}
}

func TestService_UseSession_OnlyAcceptsValidSessionsOfActiveUsers(t *testing.T) {
	activeUser := accounts.User{ID: 1, IsAdmin: true, IsActive: true}
	tests := map[string]struct {
		expiresAt  time.Time
		sessionErr error
		user       accounts.User
		wantErr    error
	}{
		"valid":            {expiresAt: now.Add(time.Second), user: activeUser},
		"expires now":      {expiresAt: now, user: activeUser, wantErr: domain.ErrNotFound},
		"expired":          {expiresAt: now.Add(-time.Hour), user: activeUser, wantErr: domain.ErrNotFound},
		"unknown session":  {sessionErr: domain.ErrNotFound, user: activeUser, wantErr: domain.ErrNotFound},
		"unknown user":     {expiresAt: now.Add(time.Hour), wantErr: domain.ErrNotFound},
		"inactive user":    {expiresAt: now.Add(time.Hour), user: accounts.User{ID: 1}, wantErr: domain.ErrNotFound},
		"repository fails": {sessionErr: errRepo, user: activeUser, wantErr: errRepo},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			service, _ := newService(&fakes.AccountRepository{
				GetSessionFunc: func(_ context.Context, id string) (accounts.Session, error) {
					return accounts.Session{ID: id, UserID: 1, ExpiresAt: tt.expiresAt}, tt.sessionErr
				},
				GetUserFunc: returnsUser(tt.user),
			})

			use, err := service.UseSession(context.Background(), "session")

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("expected error %v, got %v", tt.wantErr, err)
			}
			if tt.wantErr == nil && use.User != activeUser {
				t.Errorf("expected %+v, got %+v", activeUser, use.User)
			}
		})
	}
}

func TestService_UseSession_AddsAnHourToTheDeadlineWhenAtMostAnHourIsLeft(t *testing.T) {
	tests := map[string]struct {
		left       time.Duration
		isInactive bool
		setErr     error
		wantLeft   time.Duration
		wantStored bool
	}{
		"more than an hour": {left: time.Hour + time.Second, wantLeft: time.Hour + time.Second},
		"an hour":           {left: time.Hour, wantLeft: 2 * time.Hour, wantStored: true},
		"50 minutes":        {left: 50 * time.Minute, wantLeft: 110 * time.Minute, wantStored: true},
		"storing fails":     {left: 50 * time.Minute, setErr: errRepo, wantLeft: 50 * time.Minute},
		"inactive user":     {left: 50 * time.Minute, isInactive: true},
		"expired":           {left: 0},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			var stored time.Time
			service, _ := newService(&fakes.AccountRepository{
				GetSessionFunc: func(_ context.Context, id string) (accounts.Session, error) {
					return accounts.Session{ID: id, UserID: 1, ExpiresAt: now.Add(tt.left)}, nil
				},
				GetUserFunc: returnsUser(accounts.User{ID: 1, IsActive: !tt.isInactive}),
				SetSessionExpiryFunc: func(_ context.Context, _ string, expiresAt time.Time) error {
					if tt.setErr == nil {
						stored = expiresAt
					}
					return tt.setErr
				},
			})

			use, err := service.UseSession(context.Background(), "session")

			if isRejected := tt.wantLeft == 0; isRejected {
				if !errors.Is(err, domain.ErrNotFound) || !stored.IsZero() {
					t.Errorf("expected ErrNotFound and no extension, got %v and %v", err, stored)
				}
				return
			}
			if err != nil || !use.Session.ExpiresAt.Equal(now.Add(tt.wantLeft)) || use.WasExtended != tt.wantStored {
				t.Errorf("expected %v to be left, got %+v (error: %v)", tt.wantLeft, use, err)
			}
			if tt.wantStored != stored.Equal(now.Add(tt.wantLeft)) {
				t.Errorf("unexpected stored deadline %v", stored)
			}
		})
	}
}

func TestService_CleanUp_DeletesSessionsAndTokensEvenWhenOneFails(t *testing.T) {
	var sessionsAt, tokensAt time.Time
	var sessionsErr error
	service, _ := newService(&fakes.AccountRepository{
		DeleteExpiredSessionsFunc: func(_ context.Context, at time.Time) (int, error) {
			sessionsAt = at
			return 5, sessionsErr
		},
		DeleteInvalidResetTokensFunc: func(_ context.Context, at time.Time) (int, error) {
			tokensAt = at
			return 2, nil
		},
	})
	if err := service.CleanUp(context.Background()); err != nil {
		t.Errorf("expected no error, got %v", err)
	}

	sessionsErr, tokensAt = errRepo, time.Time{}
	if err := service.CleanUp(context.Background()); !errors.Is(err, errRepo) {
		t.Errorf("expected the repository's error, got %v", err)
	}
	if !sessionsAt.Equal(now) || !tokensAt.Equal(now) {
		t.Errorf("expected both to be cleaned up at %v, got %v and %v", now, sessionsAt, tokensAt)
	}
}
