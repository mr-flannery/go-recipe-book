package accounts

import (
	"context"
	"errors"
	"log/slog"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

// ErrInvalidResetToken also covers expired and already used tokens.
var ErrInvalidResetToken = errors.New("invalid or expired reset token")

// RequestPasswordReset sends the user a link to set a new password. It only logs failures and
// unknown emails, so that callers can't reveal whose address is registered. It takes longer for
// registered addresses, so nobody outside may be able to notice how long it takes.
func (s *Service) RequestPasswordReset(ctx context.Context, email string) {
	user, err := onlyActive(s.Repo.GetUserByEmail(ctx, email))
	if errors.Is(err, domain.ErrNotFound) {
		slog.InfoContext(ctx, "Password reset requested for unknown email")
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "Failed to look up user for password reset", "error", err)
		return
	}

	token := newSecret()
	err = s.Repo.InsertResetToken(ctx, PasswordResetToken{
		UserID:    user.ID,
		TokenHash: hashSecret(token),
		ExpiresAt: s.Now().Add(ResetTokenDuration),
	})
	if err != nil {
		slog.ErrorContext(ctx, "Failed to store password reset token", "user_id", user.ID, "error", err)
		return
	}
	if err := s.Notifier.PasswordResetRequested(ctx, user, token); err != nil {
		slog.ErrorContext(ctx, "Failed to send password reset email", "user_id", user.ID, "error", err)
		return
	}
	slog.InfoContext(ctx, "Password reset email sent", "user_id", user.ID)
}

// CheckResetToken returns ErrInvalidResetToken if ResetPassword would refuse the token.
func (s *Service) CheckResetToken(ctx context.Context, token string) error {
	resetToken, err := s.Repo.GetResetToken(ctx, hashSecret(token))
	if errors.Is(err, domain.ErrNotFound) {
		return ErrInvalidResetToken
	}
	if err != nil {
		return err
	}
	if !resetToken.IsValid(s.Now()) {
		return ErrInvalidResetToken
	}
	return nil
}

// ResetPassword also ends all sessions of the user, whose ID it returns.
func (s *Service) ResetPassword(ctx context.Context, token, newPassword string) (userID int, err error) {
	passwordHash, err := HashPasswordContext(ctx, newPassword)
	if err != nil {
		return 0, err
	}
	err = s.Repo.Atomically(ctx, func(tx Repository) error {
		var err error
		userID, err = tx.ClaimValidResetToken(ctx, hashSecret(token), s.Now())
		if errors.Is(err, domain.ErrNotFound) {
			return ErrInvalidResetToken
		}
		if err != nil {
			return err
		}
		if err := tx.SetPasswordHash(ctx, userID, passwordHash); err != nil {
			return err
		}
		return tx.DeleteSessionsOfUser(ctx, userID)
	})
	if err != nil {
		return 0, err
	}
	return userID, nil
}
