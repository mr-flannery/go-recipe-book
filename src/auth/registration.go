package auth

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/store"
)

type RegistrationRequest struct {
	ID           int
	Username     string
	Email        string
	PasswordHash string
	RequestedAt  time.Time
	Status       string
	ReviewedBy   *int
	ReviewedAt   *time.Time
}

func CreateRegistrationRequest(ctx context.Context, authStore store.AuthStore, username, email, password string) error {
	if err := ValidatePasswordStrength(password); err != nil {
		return fmt.Errorf("password validation failed: %w", err)
	}

	passwordHash, err := HashPasswordContext(ctx, password)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}

	return authStore.CreateRegistrationRequest(ctx, username, email, passwordHash)
}

func GetPendingRegistrations(ctx context.Context, authStore store.AuthStore) ([]RegistrationRequest, error) {
	storeReqs, err := authStore.GetPendingRegistrations(ctx)
	if err != nil {
		return nil, err
	}

	reqs := make([]RegistrationRequest, len(storeReqs))
	for i, r := range storeReqs {
		reqs[i] = RegistrationRequest{
			ID:           r.ID,
			Username:     r.Username,
			Email:        r.Email,
			PasswordHash: r.PasswordHash,
			RequestedAt:  r.RequestedAt,
			Status:       r.Status,
		}
	}
	return reqs, nil
}

func GetAllRegistrations(ctx context.Context, authStore store.AuthStore) ([]RegistrationRequest, error) {
	storeReqs, err := authStore.GetAllRegistrations(ctx)
	if err != nil {
		return nil, err
	}

	reqs := make([]RegistrationRequest, len(storeReqs))
	for i, r := range storeReqs {
		reqs[i] = RegistrationRequest{
			ID:           r.ID,
			Username:     r.Username,
			Email:        r.Email,
			PasswordHash: r.PasswordHash,
			RequestedAt:  r.RequestedAt,
			Status:       r.Status,
		}
	}
	return reqs, nil
}

func GetAllRegistrationsPaginated(ctx context.Context, authStore store.AuthStore, limit, offset int) ([]RegistrationRequest, error) {
	storeReqs, err := authStore.GetAllRegistrationsPaginated(ctx, limit, offset)
	if err != nil {
		return nil, err
	}

	reqs := make([]RegistrationRequest, len(storeReqs))
	for i, r := range storeReqs {
		reqs[i] = RegistrationRequest{
			ID:           r.ID,
			Username:     r.Username,
			Email:        r.Email,
			PasswordHash: r.PasswordHash,
			RequestedAt:  r.RequestedAt,
			Status:       r.Status,
		}
	}
	return reqs, nil
}

func CountAllRegistrations(ctx context.Context, authStore store.AuthStore) (int, error) {
	return authStore.CountAllRegistrations(ctx)
}

func ApproveRegistration(ctx context.Context, authStore store.AuthStore, requestID int, adminID int) error {
	return authStore.ApproveRegistration(ctx, requestID, adminID)
}

func RejectRegistration(ctx context.Context, authStore store.AuthStore, requestID int, adminID int) error {
	return authStore.RejectRegistration(ctx, requestID, adminID)
}

func GetRegistrationRequestByID(ctx context.Context, authStore store.AuthStore, requestID int) (*RegistrationRequest, error) {
	reqs, err := authStore.GetPendingRegistrations(ctx)
	if err != nil {
		return nil, err
	}

	for _, r := range reqs {
		if r.ID == requestID {
			return &RegistrationRequest{
				ID:           r.ID,
				Username:     r.Username,
				Email:        r.Email,
				PasswordHash: r.PasswordHash,
				RequestedAt:  r.RequestedAt,
				Status:       r.Status,
			}, nil
		}
	}

	return nil, fmt.Errorf("registration request not found")
}

func CreateSeedAdmin(ctx context.Context, authStore store.AuthStore, username, email, password string) error {
	exists, err := authStore.UserExists(ctx, username)
	if err != nil {
		return fmt.Errorf("failed to check existing admin: %w", err)
	}
	if exists {
		slog.Info("Seed admin already exists, skipping creation", "username", username, "email", email)
		return nil
	}

	passwordHash, err := HashPasswordContext(ctx, password)
	if err != nil {
		return fmt.Errorf("failed to hash admin password: %w", err)
	}

	err = authStore.CreateUser(ctx, username, email, passwordHash, true)
	if err != nil {
		return fmt.Errorf("failed to create seed admin: %w", err)
	}

	fmt.Printf("Created seed admin account: %s\n", username)
	return nil
}
