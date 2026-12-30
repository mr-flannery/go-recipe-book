package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/domain"
)

// AccountRepository implements accounts.Repository.
type AccountRepository struct {
	session
}

func NewAccountRepository(db *sql.DB) *AccountRepository {
	return &AccountRepository{session: newSession(db)}
}

func (r *AccountRepository) Atomically(ctx context.Context, run func(tx accounts.Repository) error) error {
	return r.atomically(ctx, func(tx session) error { return run(&AccountRepository{tx}) })
}

// changeOne returns domain.ErrNotFound if the statement affects no row. action describes the
// statement in errors.
func (r *AccountRepository) changeOne(ctx context.Context, action, query string, args ...any) error {
	count, err := r.execCounting(ctx, query, args...)
	if err == nil && count == 0 {
		err = domain.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("failed to %s: %w", action, err)
	}
	return nil
}

const selectUsers = `
	SELECT id, username, email, password_hash, is_admin, is_active, created_at, last_login, COALESCE(language, '')
	FROM users`

func scanUser(row scanner) (accounts.User, error) {
	var user accounts.User
	var isAdmin, isActive sql.NullBool
	err := row.Scan(&user.ID, &user.Username, &user.Email, &user.PasswordHash, &isAdmin, &isActive, &user.CreatedAt, &user.LastLogin, &user.Language)
	user.IsAdmin, user.IsActive = isAdmin.Bool, isActive.Bool
	return user, err
}

func (r *AccountRepository) getUser(ctx context.Context, condition string, value any) (accounts.User, error) {
	user, err := scanUser(r.QueryRowContext(ctx, selectUsers+" WHERE "+condition, value))
	if err != nil {
		return accounts.User{}, fmt.Errorf("failed to get user: %w", notFoundOr(err))
	}
	return user, nil
}

func (r *AccountRepository) GetUser(ctx context.Context, id int) (accounts.User, error) {
	return r.getUser(ctx, "id = $1", id)
}

func (r *AccountRepository) GetUserByEmail(ctx context.Context, email string) (accounts.User, error) {
	return r.getUser(ctx, "email = $1", email)
}

func (r *AccountRepository) GetUserByUsername(ctx context.Context, username string) (accounts.User, error) {
	return r.getUser(ctx, "username = $1", username)
}

func (r *AccountRepository) ListUsers(ctx context.Context) ([]accounts.User, error) {
	return queryAll(ctx, r, "users", scanUser, selectUsers+" ORDER BY username ASC")
}

func (r *AccountRepository) InsertUser(ctx context.Context, user accounts.User) error {
	query := `
		INSERT INTO users (username, email, password_hash, is_admin, is_active, created_at, language)
		VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''))`
	_, err := r.ExecContext(ctx, query, user.Username, user.Email, user.PasswordHash, user.IsAdmin, user.IsActive, user.CreatedAt, user.Language)
	if err != nil {
		return fmt.Errorf("failed to insert user: %w", err)
	}
	return nil
}

func (r *AccountRepository) SetPasswordHash(ctx context.Context, userID int, passwordHash string) error {
	return r.changeOne(ctx, "update password", "UPDATE users SET password_hash = $1 WHERE id = $2", passwordHash, userID)
}

func (r *AccountRepository) SetLanguage(ctx context.Context, userID int, language domain.Language) error {
	return r.changeOne(ctx, "update language", "UPDATE users SET language = $1 WHERE id = $2", language, userID)
}

func (r *AccountRepository) SetLastLogin(ctx context.Context, userID int, at time.Time) error {
	return r.changeOne(ctx, "update last login", "UPDATE users SET last_login = $1 WHERE id = $2", at, userID)
}

func (r *AccountRepository) OrphanContent(ctx context.Context, userID int) error {
	for _, table := range []string{"recipes", "comments"} {
		if _, err := r.ExecContext(ctx, "UPDATE "+table+" SET author_id = NULL WHERE author_id = $1", userID); err != nil {
			return fmt.Errorf("failed to orphan %s: %w", table, err)
		}
	}
	return nil
}

func (r *AccountRepository) DeleteUser(ctx context.Context, id int) error {
	return r.changeOne(ctx, "delete user", "DELETE FROM users WHERE id = $1", id)
}

func (r *AccountRepository) InsertSession(ctx context.Context, session accounts.Session) error {
	query := `
		INSERT INTO sessions (id, user_id, created_at, expires_at, ip_address, user_agent)
		VALUES ($1, $2, $3, $4, $5, $6)`
	_, err := r.ExecContext(ctx, query, session.ID, session.UserID, session.CreatedAt, session.ExpiresAt, session.IPAddress, session.UserAgent)
	if err != nil {
		return fmt.Errorf("failed to insert session: %w", err)
	}
	return nil
}

func (r *AccountRepository) GetSession(ctx context.Context, id string) (accounts.Session, error) {
	query := "SELECT id, user_id, created_at, expires_at, ip_address, user_agent FROM sessions WHERE id = $1"
	var session accounts.Session
	err := r.QueryRowContext(ctx, query, id).Scan(
		&session.ID, &session.UserID, &session.CreatedAt, &session.ExpiresAt, &session.IPAddress, &session.UserAgent)
	if err != nil {
		return accounts.Session{}, fmt.Errorf("failed to get session: %w", notFoundOr(err))
	}
	return session, nil
}

func (r *AccountRepository) SetSessionExpiry(ctx context.Context, id string, expiresAt time.Time) error {
	return r.changeOne(ctx, "extend session", "UPDATE sessions SET expires_at = $1 WHERE id = $2", expiresAt, id)
}

func (r *AccountRepository) DeleteSession(ctx context.Context, id string) error {
	if _, err := r.ExecContext(ctx, "DELETE FROM sessions WHERE id = $1", id); err != nil {
		return fmt.Errorf("failed to delete session: %w", err)
	}
	return nil
}

func (r *AccountRepository) DeleteSessionsOfUser(ctx context.Context, userID int) error {
	if _, err := r.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = $1", userID); err != nil {
		return fmt.Errorf("failed to delete user sessions: %w", err)
	}
	return nil
}

func (r *AccountRepository) DeleteExpiredSessions(ctx context.Context, now time.Time) (int, error) {
	count, err := r.execCounting(ctx, "DELETE FROM sessions WHERE expires_at <= $1", now)
	if err != nil {
		return 0, fmt.Errorf("failed to delete expired sessions: %w", err)
	}
	return count, nil
}

func (r *AccountRepository) InsertResetToken(ctx context.Context, token accounts.PasswordResetToken) error {
	query := "INSERT INTO password_reset_tokens (user_id, token_hash, expires_at) VALUES ($1, $2, $3)"
	if _, err := r.ExecContext(ctx, query, token.UserID, token.TokenHash, token.ExpiresAt); err != nil {
		return fmt.Errorf("failed to insert password reset token: %w", err)
	}
	return nil
}

func (r *AccountRepository) GetResetToken(ctx context.Context, tokenHash string) (accounts.PasswordResetToken, error) {
	query := "SELECT id, user_id, token_hash, expires_at, used_at FROM password_reset_tokens WHERE token_hash = $1"
	var token accounts.PasswordResetToken
	err := r.QueryRowContext(ctx, query, tokenHash).Scan(&token.ID, &token.UserID, &token.TokenHash, &token.ExpiresAt, &token.UsedAt)
	if err != nil {
		return accounts.PasswordResetToken{}, fmt.Errorf("failed to get password reset token: %w", notFoundOr(err))
	}
	return token, nil
}

func (r *AccountRepository) ClaimValidResetToken(ctx context.Context, tokenHash string, now time.Time) (int, error) {
	query := `
		UPDATE password_reset_tokens
		SET used_at = $2
		WHERE token_hash = $1 AND used_at IS NULL AND expires_at > $2
		RETURNING user_id`
	userID, err := scanValue[int](r.QueryRowContext(ctx, query, tokenHash, now))
	if err != nil {
		return 0, fmt.Errorf("failed to claim password reset token: %w", notFoundOr(err))
	}
	return userID, nil
}

func (r *AccountRepository) DeleteInvalidResetTokens(ctx context.Context, now time.Time) (int, error) {
	count, err := r.execCounting(ctx, "DELETE FROM password_reset_tokens WHERE expires_at <= $1 OR used_at IS NOT NULL", now)
	if err != nil {
		return 0, fmt.Errorf("failed to delete invalid password reset tokens: %w", err)
	}
	return count, nil
}
