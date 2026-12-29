package accounts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

// ErrInvalidCredentials doesn't tell whether the email or the password is wrong.
var ErrInvalidCredentials = domain.Invalid("Invalid username or password. Please try again.")

type LoginAttempt struct {
	Email     string
	Password  string
	IPAddress string
	UserAgent string
}

// Login starts a session. It returns ErrInvalidCredentials unless the email belongs to an
// active user with this password.
func (s *Service) Login(ctx context.Context, attempt LoginAttempt) (Session, error) {
	user, err := onlyActive(s.Repo.GetUserByEmail(ctx, attempt.Email))
	if errors.Is(err, domain.ErrNotFound) {
		// A faster answer would reveal that there is no such account.
		simulatePasswordCheck(ctx, attempt.Password)
		return Session{}, ErrInvalidCredentials
	}
	if err != nil {
		return Session{}, fmt.Errorf("failed to look up user for login: %w", err)
	}
	if !s.authenticate(ctx, user, attempt.Password) {
		return Session{}, ErrInvalidCredentials
	}

	now := s.Now()
	session := Session{
		ID:        newSecret(),
		UserID:    user.ID,
		CreatedAt: now,
		ExpiresAt: now.Add(SessionDuration),
		IPAddress: attempt.IPAddress,
		UserAgent: attempt.UserAgent,
	}
	if err := s.Repo.InsertSession(ctx, session); err != nil {
		return Session{}, err
	}
	return session, nil
}

func (s *Service) authenticate(ctx context.Context, user User, password string) bool {
	if err := VerifyPasswordContext(ctx, password, user.PasswordHash); err != nil {
		return false
	}
	if err := s.Repo.SetLastLogin(ctx, user.ID, s.Now()); err != nil {
		slog.WarnContext(ctx, "Failed to update last login", "user_id", user.ID, "error", err)
	}
	return true
}

func (s *Service) Logout(ctx context.Context, sessionID string) error {
	return s.Repo.DeleteSession(ctx, sessionID)
}

type SessionUse struct {
	User    User
	Session Session
	// WasExtended says that Session.ExpiresAt is later than before.
	WasExtended bool
}

// UseSession extends the session if it is about to expire. It returns domain.ErrNotFound if the
// session has expired or its user is not active.
func (s *Service) UseSession(ctx context.Context, sessionID string) (SessionUse, error) {
	session, err := s.Repo.GetSession(ctx, sessionID)
	if err != nil {
		return SessionUse{}, err
	}
	now := s.Now()
	if session.IsExpired(now) {
		return SessionUse{}, domain.ErrNotFound
	}
	user, err := s.ActiveUser(ctx, session.UserID)
	if err != nil {
		return SessionUse{}, err
	}

	extended, isDue := session.extended(now)
	if isDue {
		if err := s.Repo.SetSessionExpiry(ctx, sessionID, extended.ExpiresAt); err != nil {
			slog.WarnContext(ctx, "Failed to extend session", "user_id", user.ID, "error", err)
			return SessionUse{User: user, Session: session}, nil
		}
	}
	return SessionUse{User: user, Session: extended, WasExtended: isDue}, nil
}

// CleanUp deletes sessions and reset tokens that can no longer be used.
func (s *Service) CleanUp(ctx context.Context) error {
	now := s.Now()
	sessions, sessionsErr := s.Repo.DeleteExpiredSessions(ctx, now)
	tokens, tokensErr := s.Repo.DeleteInvalidResetTokens(ctx, now)
	if sessions > 0 || tokens > 0 {
		slog.InfoContext(ctx, "Cleaned up sessions and password reset tokens", "sessions", sessions, "reset_tokens", tokens)
	}
	return errors.Join(sessionsErr, tokensErr)
}
