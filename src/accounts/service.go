package accounts

import (
	"context"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

// Service holds the use cases around users.
type Service struct {
	ServiceDeps
}

type ServiceDeps struct {
	Repo     Repository
	Recipes  RecipeData
	Notifier Notifier
	// Cipher may be nil. New API keys can then only be shown once.
	Cipher KeyCipher
	Now    domain.Clock

	// Admin gets created at startup, is told about registrations, and is who requests with a
	// legacy API key act as.
	Admin Contact
	// LegacyAPIKeys are valid in addition to the stored ones.
	LegacyAPIKeys []string
}

func NewService(deps ServiceDeps) *Service {
	return &Service{ServiceDeps: deps}
}

// ActiveUser returns domain.ErrNotFound for deactivated users.
func (s *Service) ActiveUser(ctx context.Context, userID int) (User, error) {
	return onlyActive(s.Repo.GetUser(ctx, userID))
}

func onlyActive(user User, err error) (User, error) {
	if err != nil {
		return User{}, err
	}
	if !user.IsActive {
		return User{}, domain.ErrNotFound
	}
	return user, nil
}
