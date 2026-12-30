package accounts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

var (
	ErrUserExists          = domain.Invalid("username or email already exists")
	ErrRegistrationPending = domain.Invalid("registration request already pending for this username or email")
)

// Register asks an admin for an account.
func (s *Service) Register(ctx context.Context, username, email, password string, language domain.Language) error {
	passwordHash, err := HashPasswordContext(ctx, password)
	if err != nil {
		return err
	}
	request := RegistrationRequest{
		Username:     username,
		Email:        email,
		PasswordHash: passwordHash,
		RequestedAt:  s.Now(),
		Status:       RegistrationPending,
		Language:     language,
	}
	if err := s.Repo.InsertRegistration(ctx, request); err != nil {
		return err
	}
	admin := s.Admin
	if user, err := s.Repo.GetUserByUsername(ctx, admin.Username); err == nil {
		admin.Language = user.Language
	}
	if err := s.Notifier.RegistrationRequested(ctx, admin, request); err != nil {
		slog.ErrorContext(ctx, "Failed to send admin notification email", "error", err)
	}
	return nil
}

// Approve creates an active user without admin rights from a pending request.
func (s *Service) Approve(ctx context.Context, actor domain.Actor, requestID int) (RegistrationRequest, error) {
	request, err := s.review(ctx, actor, requestID, RegistrationApproved)
	if err != nil {
		return RegistrationRequest{}, err
	}
	if err := s.Notifier.RegistrationApproved(ctx, request); err != nil {
		slog.ErrorContext(ctx, "Failed to send approval email", "registration_id", requestID, "error", err)
	}
	return request, nil
}

// Reject refuses a pending request. The user can register again.
func (s *Service) Reject(ctx context.Context, actor domain.Actor, requestID int) (RegistrationRequest, error) {
	return s.review(ctx, actor, requestID, RegistrationRejected)
}

// review returns a domain.LookupError if there is no such pending request.
func (s *Service) review(ctx context.Context, actor domain.Actor, requestID int, outcome RegistrationStatus) (RegistrationRequest, error) {
	if !actor.IsAdmin {
		return RegistrationRequest{}, domain.ErrForbidden
	}
	var request RegistrationRequest
	err := s.Repo.Atomically(ctx, func(tx Repository) error {
		var err error
		request, err = tx.GetRegistrationForReview(ctx, requestID)
		if err == nil && !request.IsPending() {
			err = domain.ErrNotFound
		}
		if err != nil {
			return &domain.LookupError{Err: err}
		}

		request = request.reviewed(outcome, actor.UserID, s.Now())
		if outcome == RegistrationApproved {
			if err := tx.InsertUser(ctx, request.newUser(s.Now())); err != nil {
				return err
			}
		}
		return tx.SaveReview(ctx, request)
	})
	return request, err
}

// RegistrationPage is one page of requests. Total counts the requests on all pages.
type RegistrationPage struct {
	Requests []RegistrationRequest
	Total    int
}

func (s *Service) ListRegistrations(ctx context.Context, actor domain.Actor, page, pageSize int) (RegistrationPage, error) {
	if !actor.IsAdmin {
		return RegistrationPage{}, domain.ErrForbidden
	}
	total, err := s.Repo.CountRegistrations(ctx)
	if err != nil {
		return RegistrationPage{}, err
	}
	requests, err := s.Repo.ListRegistrations(ctx, pageSize, (page-1)*pageSize)
	if err != nil {
		return RegistrationPage{}, err
	}
	return RegistrationPage{Requests: requests, Total: total}, nil
}

// EnsureAdminExists creates the configured admin unless the name is already taken.
func (s *Service) EnsureAdminExists(ctx context.Context, password string) error {
	_, err := s.Repo.GetUserByUsername(ctx, s.Admin.Username)
	if err == nil {
		slog.InfoContext(ctx, "Seed admin already exists, skipping creation", "username", s.Admin.Username, "email", s.Admin.Email)
		return nil
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return fmt.Errorf("failed to check existing admin: %w", err)
	}

	passwordHash, err := HashPasswordContext(ctx, password)
	if err != nil {
		return fmt.Errorf("failed to hash admin password: %w", err)
	}
	err = s.Repo.InsertUser(ctx, User{
		Username:     s.Admin.Username,
		Email:        s.Admin.Email,
		PasswordHash: passwordHash,
		IsAdmin:      true,
		IsActive:     true,
		CreatedAt:    s.Now(),
	})
	if err != nil {
		return fmt.Errorf("failed to create seed admin: %w", err)
	}
	slog.InfoContext(ctx, "Created seed admin account", "username", s.Admin.Username)
	return nil
}
