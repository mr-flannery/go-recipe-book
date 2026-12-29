package accounts_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/domain"
)

// labellingCipher implements accounts.KeyCipher.
type labellingCipher struct{ err error }

func (c labellingCipher) Encrypt(plaintext string) (string, error) {
	return "encrypted:" + plaintext, c.err
}

func (c labellingCipher) Decrypt(encrypted string) (string, error) {
	plaintext, ok := strings.CutPrefix(encrypted, "encrypted:")
	if !ok {
		return "", errors.New("wrong key")
	}
	return plaintext, nil
}

func TestService_CreateAPIKey_StoresHashAndPrefix(t *testing.T) {
	for name, cipher := range map[string]accounts.KeyCipher{"with encryption": labellingCipher{}, "without encryption": nil} {
		t.Run(name, func(t *testing.T) {
			var stored accounts.APIKey
			service, _ := newService(&fakes.AccountRepository{
				InsertAPIKeyFunc: func(_ context.Context, key accounts.APIKey) error {
					stored = key
					return nil
				},
			})
			service.Cipher = cipher

			created, err := service.CreateAPIKey(context.Background(), member, "  script ")
			if err != nil {
				t.Fatalf("expected no error, got %v", err)
			}

			key := created.DecryptedKey
			if !strings.HasPrefix(key, "rb_") || len(key) != 67 {
				t.Errorf("unexpected key %q", key)
			}
			want := accounts.APIKey{UserID: 1, Name: "script", KeyHash: sha256Hex(key), KeyPrefix: key[:10], CreatedAt: now}
			if cipher != nil {
				want.EncryptedKey = "encrypted:" + key
			}
			if stored != want || created.APIKey != want {
				t.Errorf("expected key %+v, got %+v and stored %+v", want, created.APIKey, stored)
			}
		})
	}
}

func TestService_CreateAPIKey_StoresNothingWhenItIsRefused(t *testing.T) {
	tests := map[string]struct {
		actor       domain.Actor
		name        string
		cipher      accounts.KeyCipher
		wantErr     error
		wantMessage string
	}{
		"visitor":          {actor: visitor, name: "script", wantErr: domain.ErrForbidden},
		"blank name":       {actor: member, name: "  ", wantErr: domain.ErrInvalid, wantMessage: "API key name is required."},
		"long name":        {actor: member, name: strings.Repeat("a", 101), wantErr: domain.ErrInvalid, wantMessage: "API key name must be 100 characters or less."},
		"encryption fails": {actor: member, name: "script", cipher: labellingCipher{err: errRepo}, wantErr: errRepo},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			service, _ := newService(&fakes.AccountRepository{
				InsertAPIKeyFunc: func(context.Context, accounts.APIKey) error {
					t.Error("expected no key")
					return nil
				},
			})
			service.Cipher = tt.cipher
			_, err := service.CreateAPIKey(context.Background(), tt.actor, tt.name)
			if !errors.Is(err, tt.wantErr) || (tt.wantMessage != "" && err.Error() != tt.wantMessage) {
				t.Errorf("expected %v %q, got %v", tt.wantErr, tt.wantMessage, err)
			}
		})
	}

	service, _ := newService(&fakes.AccountRepository{})
	if _, err := service.CreateAPIKey(context.Background(), member, strings.Repeat("a", 100)); err != nil {
		t.Errorf("expected a name with 100 characters to be allowed, got %v", err)
	}
}

func TestService_ListAPIKeys_RevealsKeysThatCanBeDecrypted(t *testing.T) {
	service, _ := newService(&fakes.AccountRepository{
		ListAPIKeysFunc: func(_ context.Context, userID int) ([]accounts.APIKey, error) {
			return []accounts.APIKey{
				{ID: 1, UserID: userID, EncryptedKey: "encrypted:rb_1"},
				{ID: 2, UserID: userID, EncryptedKey: "broken"},
				{ID: 3, UserID: userID},
			}, nil
		},
	})
	for name, tt := range map[string]struct {
		cipher accounts.KeyCipher
		want   string
	}{"with cipher": {labellingCipher{}, "rb_1"}, "without cipher": {nil, ""}} {
		t.Run(name, func(t *testing.T) {
			service.Cipher = tt.cipher
			keys, err := service.ListAPIKeys(context.Background(), member)
			if err != nil || len(keys) != 3 {
				t.Fatalf("expected 3 keys, got %v (error: %v)", keys, err)
			}
			if keys[0].DecryptedKey != tt.want || keys[1].DecryptedKey != "" || keys[2].DecryptedKey != "" {
				t.Errorf("unexpected keys: %+v", keys)
			}
		})
	}
}

func TestService_DeleteAPIKey_OnlyDeletesOwnKeys(t *testing.T) {
	var gotUserID, gotKeyID int
	service, _ := newService(&fakes.AccountRepository{
		DeleteAPIKeyFunc: func(_ context.Context, userID, id int) error {
			gotUserID, gotKeyID = userID, id
			return nil
		},
	})
	if err := service.DeleteAPIKey(context.Background(), member, 7); err != nil || gotUserID != 1 || gotKeyID != 7 {
		t.Errorf("expected key 7 of user 1 to be deleted, got key %d of user %d (error: %v)", gotKeyID, gotUserID, err)
	}
	if err := service.DeleteAPIKey(context.Background(), visitor, 7); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("expected ErrForbidden for a visitor, got %v", err)
	}
}

func TestService_AuthenticateAPIKey_AcceptsStoredAndLegacyKeysOfActiveUsers(t *testing.T) {
	tests := map[string]struct {
		key          string
		isActive     bool
		wantUser     int
		wantKeyNamed string
		wantErr      error
	}{
		"stored key":                  {key: "rb_1", isActive: true, wantUser: 1, wantKeyNamed: "script"},
		"stored key of inactive user": {key: "rb_1", isActive: false, wantErr: domain.ErrNotFound},
		"legacy key":                  {key: "legacy-key", isActive: true, wantUser: 9, wantKeyNamed: "legacy-config-key"},
		"legacy key, inactive admin":  {key: "legacy-key", isActive: false, wantErr: domain.ErrNotFound},
		"unknown key":                 {key: "rb_2", isActive: true, wantErr: domain.ErrNotFound},
		"empty key":                   {key: "", isActive: true, wantErr: domain.ErrNotFound},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			service, _ := newService(&fakes.AccountRepository{
				GetAPIKeyByHashFunc: func(_ context.Context, keyHash string) (accounts.APIKey, error) {
					if keyHash != sha256Hex("rb_1") {
						return accounts.APIKey{}, domain.ErrNotFound
					}
					return accounts.APIKey{ID: 3, UserID: 1, Name: "script"}, nil
				},
				GetUserFunc: returnsUser(accounts.User{ID: 1, IsActive: tt.isActive}),
				GetUserByUsernameFunc: func(_ context.Context, username string) (accounts.User, error) {
					if username != "boss" {
						return accounts.User{}, domain.ErrNotFound
					}
					return accounts.User{ID: 9, IsActive: tt.isActive}, nil
				},
			})

			key, user, err := service.AuthenticateAPIKey(context.Background(), tt.key)

			if !errors.Is(err, tt.wantErr) || user.ID != tt.wantUser || key.UserID != tt.wantUser || key.Name != tt.wantKeyNamed {
				t.Errorf("unexpected key %+v of user %+v (error: %v)", key, user, err)
			}
		})
	}
}

func TestService_RecordAPIKeyUse_SkipsLegacyKeys(t *testing.T) {
	var recorded []int
	service, _ := newService(&fakes.AccountRepository{
		SetAPIKeyLastUsedFunc: func(_ context.Context, id int, at time.Time) error {
			recorded = append(recorded, id)
			if !at.Equal(now) {
				t.Errorf("expected time %v, got %v", now, at)
			}
			return nil
		},
	})
	for _, key := range []accounts.APIKey{{ID: 3}, {Name: "legacy-config-key"}} {
		if err := service.RecordAPIKeyUse(context.Background(), key); err != nil {
			t.Errorf("expected no error, got %v", err)
		}
	}
	if len(recorded) != 1 || recorded[0] != 3 {
		t.Errorf("expected only the use of key 3 to be recorded, got %v", recorded)
	}
}
