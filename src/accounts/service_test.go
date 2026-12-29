package accounts_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/domain"
)

const validPassword = "ValidPassword123!"

var (
	now     = time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	errRepo = errors.New("connection refused")

	visitor = domain.Actor{}
	member  = domain.Actor{UserID: 1}
	admin   = domain.Actor{UserID: 9, IsAdmin: true}
)

// notifications implements accounts.Notifier.
type notifications struct {
	requested  []accounts.RegistrationRequest
	toldAdmin  accounts.Contact
	approved   []accounts.RegistrationRequest
	resetUsers []accounts.User
	resetToken string
	err        error
}

func (n *notifications) RegistrationRequested(_ context.Context, admin accounts.Contact, request accounts.RegistrationRequest) error {
	n.toldAdmin = admin
	n.requested = append(n.requested, request)
	return n.err
}

func (n *notifications) RegistrationApproved(_ context.Context, request accounts.RegistrationRequest) error {
	n.approved = append(n.approved, request)
	return n.err
}

func (n *notifications) PasswordResetRequested(_ context.Context, user accounts.User, token string) error {
	n.resetUsers = append(n.resetUsers, user)
	n.resetToken = token
	return n.err
}

func newService(repo *fakes.AccountRepository) (*accounts.Service, *notifications) {
	notifier := &notifications{}
	return accounts.NewService(accounts.ServiceDeps{
		Repo:          repo,
		Notifier:      notifier,
		Now:           func() time.Time { return now },
		Admin:         accounts.Contact{Username: "boss", Email: "boss@example.com"},
		LegacyAPIKeys: []string{"", "legacy-key"},
	}), notifier
}

func hashPassword(t *testing.T, password string) string {
	t.Helper()
	hash, err := accounts.HashPassword(password)
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}
	return hash
}

// sha256Hex is how tokens and API keys have been stored so far, so it must not change.
func sha256Hex(secret string) string {
	hash := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(hash[:])
}

func returnsUser(user accounts.User) func(context.Context, int) (accounts.User, error) {
	return func(_ context.Context, id int) (accounts.User, error) {
		if id != user.ID {
			return accounts.User{}, domain.ErrNotFound
		}
		return user, nil
	}
}

func isLookupError(err error) bool {
	var lookup *domain.LookupError
	return errors.As(err, &lookup)
}

func TestService_ActiveUser_HidesInactiveUsers(t *testing.T) {
	repo := &fakes.AccountRepository{GetUserFunc: returnsUser(accounts.User{ID: 1, IsActive: true})}
	service, _ := newService(repo)
	if user, err := service.ActiveUser(context.Background(), 1); err != nil || user.ID != 1 {
		t.Errorf("expected the user, got %+v (error: %v)", user, err)
	}

	repo.GetUserFunc = returnsUser(accounts.User{ID: 1, IsActive: false})
	if user, err := service.ActiveUser(context.Background(), 1); !errors.Is(err, domain.ErrNotFound) || user.ID != 0 {
		t.Errorf("expected ErrNotFound for an inactive user, got %+v (error: %v)", user, err)
	}
}
