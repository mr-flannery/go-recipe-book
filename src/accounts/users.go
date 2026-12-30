package accounts

import (
	"context"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

const deletionConfirmation = "DELETE"

var (
	errAdminSelfDeletion = domain.Forbidden("Admin accounts cannot be deleted through self-service. Please contact another administrator.")
	errUnconfirmed       = domain.Invalid("Please type DELETE to confirm account deletion.")
	errWrongPassword     = domain.Invalid("Incorrect password. Please try again.")

	errDeletesOwnAccount = domain.Forbidden("Cannot delete your own account")
	errDeletesAdmin      = domain.Forbidden("Cannot delete admin users")
)

func (s *Service) SaveLanguage(ctx context.Context, actor domain.Actor, language domain.Language) error {
	if actor.IsAnonymous() {
		return domain.ErrForbidden
	}
	if !language.IsSupported() {
		return domain.Invalid("This language is not available.")
	}
	return s.Repo.SetLanguage(ctx, actor.UserID, language)
}

func (s *Service) ListUsers(ctx context.Context, actor domain.Actor) ([]User, error) {
	if !actor.IsAdmin {
		return nil, domain.ErrForbidden
	}
	return s.Repo.ListUsers(ctx)
}

// DeleteOwnAccount requires the password and the word DELETE. It is not available to admins.
func (s *Service) DeleteOwnAccount(ctx context.Context, actor domain.Actor, password, confirmation string) (User, error) {
	if actor.IsAnonymous() {
		return User{}, domain.ErrForbidden
	}
	if actor.IsAdmin {
		return User{}, errAdminSelfDeletion
	}
	if confirmation != deletionConfirmation {
		return User{}, errUnconfirmed
	}
	user, err := s.ActiveUser(ctx, actor.UserID)
	if err != nil {
		return User{}, &domain.LookupError{Err: err}
	}
	if !s.authenticate(ctx, user, password) {
		return User{}, errWrongPassword
	}
	return user, s.deleteUser(ctx, user.ID)
}

// DeleteUser is for admins, who can neither delete themselves nor each other.
func (s *Service) DeleteUser(ctx context.Context, actor domain.Actor, userID int) (User, error) {
	if !actor.IsAdmin {
		return User{}, domain.ErrForbidden
	}
	if actor.Is(userID) {
		return User{}, errDeletesOwnAccount
	}
	user, err := s.ActiveUser(ctx, userID)
	if err != nil {
		return User{}, &domain.LookupError{Err: err}
	}
	if !user.CanBeDeletedByAdmin() {
		return User{}, errDeletesAdmin
	}
	return user, s.deleteUser(ctx, user.ID)
}

// deleteUser keeps the user's recipes and comments, because others may be using them.
func (s *Service) deleteUser(ctx context.Context, userID int) error {
	return s.Repo.Atomically(ctx, func(tx Repository) error {
		if err := tx.OrphanContent(ctx, userID); err != nil {
			return err
		}
		return tx.DeleteUser(ctx, userID)
	})
}
