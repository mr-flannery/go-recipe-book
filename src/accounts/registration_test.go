package accounts_test

import (
	"context"
	"errors"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/domain"
)

func TestService_Register_StoresPendingRequestAndTellsAdmin(t *testing.T) {
	var stored accounts.RegistrationRequest
	service, notifier := newService(&fakes.AccountRepository{
		InsertRegistrationFunc: func(_ context.Context, request accounts.RegistrationRequest) error {
			stored = request
			return nil
		},
	})
	notifier.err = errors.New("email service unavailable")

	if err := service.Register(context.Background(), "newuser", "new@example.com", validPassword, domain.German); err != nil {
		t.Fatalf("expected success even though the email failed, got %v", err)
	}

	if stored.Username != "newuser" || stored.Email != "new@example.com" || !stored.IsPending() || stored.Language != domain.German || !stored.RequestedAt.Equal(now) {
		t.Errorf("unexpected request: %+v", stored)
	}
	if err := accounts.VerifyPassword(validPassword, stored.PasswordHash); err != nil {
		t.Errorf("expected the hash of the password, got %q", stored.PasswordHash)
	}
	if len(notifier.requested) != 1 || notifier.toldAdmin.Email != "boss@example.com" {
		t.Errorf("expected the admin to be told, got %+v", notifier)
	}
}

func TestService_Register_DoesNotTellAdminWhenRequestIsRefused(t *testing.T) {
	tests := map[string]struct {
		password string
		repoErr  error
		wantErr  error
	}{
		"short password":  {"Short1!", nil, accounts.ErrPasswordTooShort},
		"weak password":   {"alllowercase123!", nil, accounts.ErrPasswordTooWeak},
		"user exists":     {validPassword, accounts.ErrUserExists, accounts.ErrUserExists},
		"already pending": {validPassword, accounts.ErrRegistrationPending, accounts.ErrRegistrationPending},
		"database error":  {validPassword, errRepo, errRepo},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			service, notifier := newService(&fakes.AccountRepository{
				InsertRegistrationFunc: func(context.Context, accounts.RegistrationRequest) error { return tt.repoErr },
			})
			if err := service.Register(context.Background(), "newuser", "new@example.com", tt.password, domain.English); !errors.Is(err, tt.wantErr) {
				t.Errorf("expected %v, got %v", tt.wantErr, err)
			}
			if len(notifier.requested) != 0 {
				t.Error("expected no notification")
			}
		})
	}
}

type reviewed struct {
	users  []accounts.User
	review accounts.RegistrationRequest
}

func repositoryWithRequest(status accounts.RegistrationStatus) (*fakes.AccountRepository, *reviewed) {
	result := &reviewed{}
	return &fakes.AccountRepository{
		GetRegistrationForReviewFunc: func(_ context.Context, id int) (accounts.RegistrationRequest, error) {
			if id != 5 {
				return accounts.RegistrationRequest{}, domain.ErrNotFound
			}
			return accounts.RegistrationRequest{ID: 5, Username: "newuser", Email: "new@example.com", PasswordHash: "hash", Status: status}, nil
		},
		InsertUserFunc: func(_ context.Context, user accounts.User) error {
			result.users = append(result.users, user)
			return nil
		},
		SaveReviewFunc: func(_ context.Context, request accounts.RegistrationRequest) error {
			result.review = request
			return nil
		},
	}, result
}

func assertReview(t *testing.T, got accounts.RegistrationRequest, status accounts.RegistrationStatus) {
	t.Helper()
	if got.ID != 5 || got.Status != status {
		t.Errorf("expected request 5 to be %s, got %+v", status, got)
	}
	if got.ReviewedBy == nil || *got.ReviewedBy != admin.UserID || got.ReviewedAt == nil || !got.ReviewedAt.Equal(now) {
		t.Errorf("expected reviewer and time to be recorded, got %+v", got)
	}
}

func TestService_Approve_CreatesActiveUserWithoutAdminRights(t *testing.T) {
	repo, result := repositoryWithRequest(accounts.RegistrationPending)
	service, notifier := newService(repo)
	notifier.err = errors.New("email service unavailable")

	request, err := service.Approve(context.Background(), admin, 5)

	if err != nil || request.Username != "newuser" {
		t.Fatalf("expected success even though the email failed, got %+v (error: %v)", request, err)
	}
	want := accounts.User{Username: "newuser", Email: "new@example.com", PasswordHash: "hash", IsActive: true, CreatedAt: now}
	if len(result.users) != 1 || result.users[0] != want {
		t.Errorf("expected user %+v, got %+v", want, result.users)
	}
	assertReview(t, result.review, accounts.RegistrationApproved)
	if len(notifier.approved) != 1 || notifier.approved[0].Email != "new@example.com" {
		t.Errorf("expected the user to be told, got %+v", notifier.approved)
	}
}

func TestService_Reject_CreatesNoUser(t *testing.T) {
	repo, result := repositoryWithRequest(accounts.RegistrationPending)
	service, notifier := newService(repo)

	if _, err := service.Reject(context.Background(), admin, 5); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	assertReview(t, result.review, accounts.RegistrationRejected)
	if len(result.users) != 0 || len(notifier.approved) != 0 {
		t.Errorf("expected neither user nor notification, got %+v and %+v", result.users, notifier.approved)
	}
}

func TestService_Review_ChangesNothingWhenItIsNotPossible(t *testing.T) {
	tests := map[string]struct {
		actor      domain.Actor
		requestID  int
		status     accounts.RegistrationStatus
		wantErr    error
		wantLookup bool
	}{
		"visitor":          {visitor, 5, accounts.RegistrationPending, domain.ErrForbidden, false},
		"member":           {member, 5, accounts.RegistrationPending, domain.ErrForbidden, false},
		"unknown request":  {admin, 6, accounts.RegistrationPending, domain.ErrNotFound, true},
		"already approved": {admin, 5, accounts.RegistrationApproved, domain.ErrNotFound, true},
		"already rejected": {admin, 5, accounts.RegistrationRejected, domain.ErrNotFound, true},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			repo, result := repositoryWithRequest(tt.status)
			service, notifier := newService(repo)
			for action, review := range map[string]func(context.Context, domain.Actor, int) (accounts.RegistrationRequest, error){
				"approve": service.Approve, "reject": service.Reject,
			} {
				if _, err := review(context.Background(), tt.actor, tt.requestID); !errors.Is(err, tt.wantErr) || isLookupError(err) != tt.wantLookup {
					t.Errorf("%s: expected %v, got %v", action, tt.wantErr, err)
				}
			}
			if len(result.users) != 0 || result.review.ID != 0 || len(notifier.approved) != 0 {
				t.Errorf("expected no changes, got %+v", result)
			}
		})
	}
}

func TestService_Approve_DoesNotTellUserWhenSavingFails(t *testing.T) {
	repo, _ := repositoryWithRequest(accounts.RegistrationPending)
	repo.InsertUserFunc = func(context.Context, accounts.User) error { return errRepo }
	service, notifier := newService(repo)

	if _, err := service.Approve(context.Background(), admin, 5); !errors.Is(err, errRepo) || isLookupError(err) {
		t.Errorf("expected the repository's error, got %v", err)
	}
	if len(notifier.approved) != 0 {
		t.Error("expected no notification")
	}
}

func TestService_ListRegistrations_ReturnsRequestedPageToAdmins(t *testing.T) {
	var gotLimit, gotOffset int
	service, _ := newService(&fakes.AccountRepository{
		CountRegistrationsFunc: func(context.Context) (int, error) { return 41, nil },
		ListRegistrationsFunc: func(_ context.Context, limit, offset int) ([]accounts.RegistrationRequest, error) {
			gotLimit, gotOffset = limit, offset
			return []accounts.RegistrationRequest{{ID: 1}}, nil
		},
	})

	page, err := service.ListRegistrations(context.Background(), admin, 3, 20)
	if err != nil || page.Total != 41 || len(page.Requests) != 1 || gotLimit != 20 || gotOffset != 40 {
		t.Errorf("unexpected page %+v with limit %d and offset %d (error: %v)", page, gotLimit, gotOffset, err)
	}
	if _, err := service.ListRegistrations(context.Background(), member, 1, 20); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("expected ErrForbidden for a member, got %v", err)
	}
}

func TestService_EnsureAdminExists_CreatesAdminWhenNameIsFree(t *testing.T) {
	var created accounts.User
	service, _ := newService(&fakes.AccountRepository{
		InsertUserFunc: func(_ context.Context, user accounts.User) error {
			created = user
			return nil
		},
	})
	if err := service.EnsureAdminExists(context.Background(), validPassword); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if created.Username != "boss" || created.Email != "boss@example.com" || !created.IsAdmin || !created.IsActive {
		t.Errorf("unexpected admin: %+v", created)
	}
	if err := accounts.VerifyPassword(validPassword, created.PasswordHash); err != nil {
		t.Errorf("expected the hash of the password, got %q", created.PasswordHash)
	}
}

func TestService_EnsureAdminExists_DoesNothingWhenNameIsTaken(t *testing.T) {
	service, _ := newService(&fakes.AccountRepository{
		GetUserByUsernameFunc: func(_ context.Context, username string) (accounts.User, error) {
			return accounts.User{ID: 1, Username: username, IsActive: false}, nil
		},
		InsertUserFunc: func(context.Context, accounts.User) error {
			t.Error("expected no new user")
			return nil
		},
	})
	if err := service.EnsureAdminExists(context.Background(), validPassword); err != nil {
		t.Errorf("expected no error, got %v", err)
	}
}

func TestService_EnsureAdminExists_ReturnsErrorWhenRepositoryFails(t *testing.T) {
	for name, repo := range map[string]*fakes.AccountRepository{
		"lookup": {GetUserByUsernameFunc: func(context.Context, string) (accounts.User, error) { return accounts.User{}, errRepo }},
		"insert": {InsertUserFunc: func(context.Context, accounts.User) error { return errRepo }},
	} {
		t.Run(name, func(t *testing.T) {
			service, _ := newService(repo)
			if err := service.EnsureAdminExists(context.Background(), validPassword); !errors.Is(err, errRepo) {
				t.Errorf("expected the repository's error, got %v", err)
			}
		})
	}
}
