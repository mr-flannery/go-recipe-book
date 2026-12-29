package postgres

import (
	"context"
	"fmt"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
)

func (r *AccountRepository) InsertAPIKey(ctx context.Context, key accounts.APIKey) error {
	query := `
		INSERT INTO api_keys (user_id, name, key_hash, key_prefix, encrypted_key, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)`
	_, err := r.ExecContext(ctx, query, key.UserID, key.Name, key.KeyHash, key.KeyPrefix, key.EncryptedKey, key.CreatedAt)
	if err != nil {
		return fmt.Errorf("failed to insert API key: %w", err)
	}
	return nil
}

const selectAPIKeys = `
	SELECT id, user_id, name, key_hash, key_prefix, COALESCE(encrypted_key, ''), created_at, last_used_at
	FROM api_keys`

func scanAPIKey(row scanner) (accounts.APIKey, error) {
	var key accounts.APIKey
	err := row.Scan(&key.ID, &key.UserID, &key.Name, &key.KeyHash, &key.KeyPrefix, &key.EncryptedKey, &key.CreatedAt, &key.LastUsedAt)
	return key, err
}

func (r *AccountRepository) GetAPIKeyByHash(ctx context.Context, keyHash string) (accounts.APIKey, error) {
	key, err := scanAPIKey(r.QueryRowContext(ctx, selectAPIKeys+" WHERE key_hash = $1", keyHash))
	if err != nil {
		return accounts.APIKey{}, fmt.Errorf("failed to get API key: %w", notFoundOr(err))
	}
	return key, nil
}

func (r *AccountRepository) ListAPIKeys(ctx context.Context, userID int) ([]accounts.APIKey, error) {
	return queryAll(ctx, r, "API keys", scanAPIKey, selectAPIKeys+" WHERE user_id = $1 ORDER BY created_at DESC", userID)
}

func (r *AccountRepository) SetAPIKeyLastUsed(ctx context.Context, id int, at time.Time) error {
	return r.changeOne(ctx, "update last use of API key", "UPDATE api_keys SET last_used_at = $1 WHERE id = $2", at, id)
}

func (r *AccountRepository) DeleteAPIKey(ctx context.Context, userID, id int) error {
	return r.changeOne(ctx, "delete API key", "DELETE FROM api_keys WHERE id = $1 AND user_id = $2", id, userID)
}
