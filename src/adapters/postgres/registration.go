package postgres

import (
	"context"
	"fmt"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
)

func (r *AccountRepository) InsertRegistration(ctx context.Context, request accounts.RegistrationRequest) error {
	userExists, err := scanValue[bool](r.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM users WHERE username = $1 OR email = $2)", request.Username, request.Email))
	if err != nil {
		return fmt.Errorf("failed to check existing users: %w", err)
	}
	if userExists {
		return accounts.ErrUserExists
	}

	// Unique indexes refuse a second pending request with the same username or email.
	inserted, err := r.execCounting(ctx, `
		INSERT INTO registration_requests (username, email, password_hash, status, requested_at, language)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''))
		ON CONFLICT DO NOTHING`,
		request.Username, request.Email, request.PasswordHash, request.Status, request.RequestedAt, request.Language)
	if err != nil {
		return fmt.Errorf("failed to insert registration request: %w", err)
	}
	if inserted == 0 {
		return accounts.ErrRegistrationPending
	}
	return nil
}

const selectRegistrations = `
	SELECT id, username, email, password_hash, requested_at, status, reviewed_by, reviewed_at, COALESCE(language, '')
	FROM registration_requests`

func scanRegistration(row scanner) (accounts.RegistrationRequest, error) {
	var request accounts.RegistrationRequest
	err := row.Scan(&request.ID, &request.Username, &request.Email, &request.PasswordHash, &request.RequestedAt,
		&request.Status, &request.ReviewedBy, &request.ReviewedAt, &request.Language)
	return request, err
}

func (r *AccountRepository) GetRegistrationForReview(ctx context.Context, id int) (accounts.RegistrationRequest, error) {
	request, err := scanRegistration(r.QueryRowContext(ctx, selectRegistrations+" WHERE id = $1 FOR UPDATE", id))
	if err != nil {
		return accounts.RegistrationRequest{}, fmt.Errorf("failed to get registration request: %w", notFoundOr(err))
	}
	return request, nil
}

func (r *AccountRepository) SaveReview(ctx context.Context, request accounts.RegistrationRequest) error {
	return r.changeOne(ctx, "update registration request",
		"UPDATE registration_requests SET status = $1, reviewed_by = $2, reviewed_at = $3 WHERE id = $4",
		request.Status, request.ReviewedBy, request.ReviewedAt, request.ID)
}

func (r *AccountRepository) ListRegistrations(ctx context.Context, limit, offset int) ([]accounts.RegistrationRequest, error) {
	return queryAll(ctx, r, "registration requests", scanRegistration,
		selectRegistrations+" ORDER BY requested_at DESC LIMIT $1 OFFSET $2", limit, offset)
}

func (r *AccountRepository) CountRegistrations(ctx context.Context) (int, error) {
	count, err := scanValue[int](r.QueryRowContext(ctx, "SELECT COUNT(*) FROM registration_requests"))
	if err != nil {
		return 0, fmt.Errorf("failed to count registration requests: %w", err)
	}
	return count, nil
}
