// Package accounts holds everything about users: how they register, log in and out, and what
// they can do with their account.
package accounts

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

type User struct {
	ID           int
	Username     string
	Email        string
	PasswordHash string
	IsAdmin      bool
	// IsActive is false for users who can neither log in nor use API keys.
	IsActive  bool
	CreatedAt time.Time
	LastLogin *time.Time
	// Language is empty if the user hasn't chosen one.
	Language domain.Language
}

// CanBeDeletedByAdmin is false for admins, who can't delete each other.
func (u User) CanBeDeletedByAdmin() bool {
	return !u.IsAdmin
}

const (
	SessionDuration = 24 * time.Hour
	// SessionExtension is added to the deadline of a session that is used when no more than
	// this is left.
	SessionExtension = time.Hour
)

type Session struct {
	ID        string
	UserID    int
	CreatedAt time.Time
	ExpiresAt time.Time
	IPAddress string
	UserAgent string
}

func (s Session) IsExpired(now time.Time) bool {
	return !now.Before(s.ExpiresAt)
}

// extended returns false if the session is not due for an extension.
func (s Session) extended(now time.Time) (Session, bool) {
	if s.IsExpired(now) || s.ExpiresAt.Sub(now) > SessionExtension {
		return s, false
	}
	s.ExpiresAt = s.ExpiresAt.Add(SessionExtension)
	return s, true
}

type RegistrationStatus string

const (
	RegistrationPending  RegistrationStatus = "pending"
	RegistrationApproved RegistrationStatus = "approved"
	RegistrationRejected RegistrationStatus = "rejected"
)

type RegistrationRequest struct {
	ID           int
	Username     string
	Email        string
	PasswordHash string
	RequestedAt  time.Time
	Status       RegistrationStatus
	// Language is the one that the user has registered in.
	Language domain.Language
	// ReviewedBy and ReviewedAt are nil while the request is pending.
	ReviewedBy *int
	ReviewedAt *time.Time
}

func (r RegistrationRequest) IsPending() bool {
	return r.Status == RegistrationPending
}

func (r RegistrationRequest) reviewed(outcome RegistrationStatus, adminID int, now time.Time) RegistrationRequest {
	r.Status = outcome
	r.ReviewedBy = &adminID
	r.ReviewedAt = &now
	return r
}

// newUser is the user that an approved request becomes.
func (r RegistrationRequest) newUser(now time.Time) User {
	return User{
		Username:     r.Username,
		Email:        r.Email,
		PasswordHash: r.PasswordHash,
		IsAdmin:      false,
		IsActive:     true,
		CreatedAt:    now,
		Language:     r.Language,
	}
}

const ResetTokenDuration = 24 * time.Hour

// PasswordResetToken lets the user set a new password once. The token itself is only known to
// the user.
type PasswordResetToken struct {
	ID        int
	UserID    int
	TokenHash string
	ExpiresAt time.Time
	UsedAt    *time.Time
}

func (t PasswordResetToken) IsValid(now time.Time) bool {
	return t.UsedAt == nil && now.Before(t.ExpiresAt)
}

type APIKey struct {
	ID        int
	UserID    int
	Name      string
	KeyHash   string
	KeyPrefix string
	// EncryptedKey is empty if encryption wasn't configured when the key was created.
	EncryptedKey string
	CreatedAt    time.Time
	LastUsedAt   *time.Time
}

// newSecret returns 64 random hexadecimal characters.
func newSecret() string {
	secret := make([]byte, 32)
	rand.Read(secret) // never returns an error
	return hex.EncodeToString(secret)
}

// hashSecret is for secrets with too much entropy to be guessed, unlike passwords.
func hashSecret(secret string) string {
	hash := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(hash[:])
}
