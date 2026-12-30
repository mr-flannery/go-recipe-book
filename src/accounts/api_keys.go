package accounts

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"strings"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

const (
	apiKeyStart         = "rb_"
	apiKeyPrefixLength  = 10
	maxAPIKeyNameLength = 100

	legacyAPIKeyName = "legacy-config-key"
)

// RevealedAPIKey is what the owner of a key gets to see.
type RevealedAPIKey struct {
	APIKey
	// DecryptedKey is empty if the key was stored without encryption or can't be decrypted.
	DecryptedKey string
}

// CreateAPIKey returns the key as it must be sent with requests. If its EncryptedKey is empty,
// this is the only chance to show it to the user.
func (s *Service) CreateAPIKey(ctx context.Context, actor domain.Actor, name string) (RevealedAPIKey, error) {
	if actor.IsAnonymous() {
		return RevealedAPIKey{}, domain.ErrForbidden
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return RevealedAPIKey{}, domain.Invalid("API key name is required.")
	}
	if len(name) > maxAPIKeyNameLength {
		return RevealedAPIKey{}, domain.Invalid("API key name must be 100 characters or less.")
	}

	return s.storeAPIKey(ctx, actor.UserID, name, apiKeyStart+newSecret())
}

func (s *Service) storeAPIKey(ctx context.Context, userID int, name, key string) (RevealedAPIKey, error) {
	apiKey := APIKey{
		UserID:    userID,
		Name:      name,
		KeyHash:   hashSecret(key),
		KeyPrefix: key[:apiKeyPrefixLength],
		CreatedAt: s.Now(),
	}
	if s.Cipher != nil {
		encrypted, err := s.Cipher.Encrypt(key)
		if err != nil {
			return RevealedAPIKey{}, err
		}
		apiKey.EncryptedKey = encrypted
	}
	if err := s.Repo.InsertAPIKey(ctx, apiKey); err != nil {
		return RevealedAPIKey{}, err
	}
	return RevealedAPIKey{APIKey: apiKey, DecryptedKey: key}, nil
}

func (s *Service) ListAPIKeys(ctx context.Context, actor domain.Actor) ([]RevealedAPIKey, error) {
	if actor.IsAnonymous() {
		return nil, domain.ErrForbidden
	}
	keys, err := s.Repo.ListAPIKeys(ctx, actor.UserID)
	if err != nil {
		return nil, err
	}
	revealed := make([]RevealedAPIKey, len(keys))
	for i, key := range keys {
		revealed[i] = RevealedAPIKey{APIKey: key}
		if key.EncryptedKey == "" || s.Cipher == nil {
			continue
		}
		decrypted, err := s.Cipher.Decrypt(key.EncryptedKey)
		if err != nil {
			slog.ErrorContext(ctx, "Failed to decrypt API key", "api_key_id", key.ID, "error", err)
			continue
		}
		revealed[i].DecryptedKey = decrypted
	}
	return revealed, nil
}

func (s *Service) DeleteAPIKey(ctx context.Context, actor domain.Actor, keyID int) error {
	if actor.IsAnonymous() {
		return domain.ErrForbidden
	}
	return s.Repo.DeleteAPIKey(ctx, actor.UserID, keyID)
}

// AuthenticateAPIKey returns the user the key belongs to. It returns domain.ErrNotFound if the
// key doesn't exist or its user is not active.
func (s *Service) AuthenticateAPIKey(ctx context.Context, key string) (APIKey, User, error) {
	if s.isLegacyAPIKey(key) {
		admin, err := onlyActive(s.Repo.GetUserByUsername(ctx, s.Admin.Username))
		if err != nil {
			return APIKey{}, User{}, err
		}
		return APIKey{Name: legacyAPIKeyName, UserID: admin.ID}, admin, nil
	}

	apiKey, err := s.Repo.GetAPIKeyByHash(ctx, hashSecret(key))
	if err != nil {
		return APIKey{}, User{}, err
	}
	user, err := s.ActiveUser(ctx, apiKey.UserID)
	if err != nil {
		return APIKey{}, User{}, err
	}
	return apiKey, user, nil
}

func (s *Service) isLegacyAPIKey(key string) bool {
	for _, legacyKey := range s.LegacyAPIKeys {
		if legacyKey != "" && subtle.ConstantTimeCompare([]byte(key), []byte(legacyKey)) == 1 {
			return true
		}
	}
	return false
}

// RecordAPIKeyUse does nothing for legacy keys, which are not stored.
func (s *Service) RecordAPIKeyUse(ctx context.Context, key APIKey) error {
	if key.ID == 0 {
		return nil
	}
	return s.Repo.SetAPIKeyLastUsed(ctx, key.ID, s.Now())
}
