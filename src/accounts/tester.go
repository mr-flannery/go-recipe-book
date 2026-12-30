package accounts

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
)

const (
	testerUsername = "tester"
	// example.com is reserved, so nobody can receive emails there.
	testerEmail = "tester@example.com"

	minTesterAPIKeyLength = 40
)

// ErrNotTestDatabase means that the database has users other than the admin, so it could be
// the production database or a copy of it.
var ErrNotTestDatabase = errors.New("the database has other users than the admin")

// EnsureTesterExists creates an account without admin rights for automated testing, with the
// given password and API key, unless the name is already taken. The caller must make sure that
// this is not the production deployment. As a second safeguard, it returns ErrNotTestDatabase
// if a deployment for testing is connected to a database that is in real use.
func (s *Service) EnsureTesterExists(ctx context.Context, password, apiKey string) error {
	if !strings.HasPrefix(apiKey, apiKeyStart) || len(apiKey) < minTesterAPIKeyLength {
		return fmt.Errorf("the tester's API key must start with %s and have at least %d characters", apiKeyStart, minTesterAPIKeyLength)
	}
	users, err := s.Repo.ListUsers(ctx)
	if err != nil {
		return fmt.Errorf("failed to list users: %w", err)
	}
	for _, user := range users {
		if user.Username == testerUsername {
			return nil
		}
	}
	for _, user := range users {
		if user.Username != s.Admin.Username {
			return ErrNotTestDatabase
		}
	}

	passwordHash, err := HashPasswordContext(ctx, password)
	if err != nil {
		return fmt.Errorf("failed to hash the tester's password: %w", err)
	}
	err = s.Repo.Atomically(ctx, func(tx Repository) error {
		if err := tx.InsertUser(ctx, User{
			Username:     testerUsername,
			Email:        testerEmail,
			PasswordHash: passwordHash,
			IsActive:     true,
			CreatedAt:    s.Now(),
		}); err != nil {
			return err
		}
		tester, err := tx.GetUserByUsername(ctx, testerUsername)
		if err != nil {
			return err
		}
		service := *s
		service.Repo = tx
		_, err = service.storeAPIKey(ctx, tester.ID, "Automated testing", apiKey)
		return err
	})
	if err != nil {
		return fmt.Errorf("failed to create tester: %w", err)
	}
	slog.InfoContext(ctx, "Created tester account", "username", testerUsername)
	return nil
}
