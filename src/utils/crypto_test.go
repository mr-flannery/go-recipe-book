package utils

import (
	"testing"
)

func TestCipher_Decrypt_ReturnsPlaintextOnlyWithSameKey(t *testing.T) {
	cipher := NewCipher([]byte("0123456789abcdef0123456789abcdef"))
	encrypted, err := cipher.Encrypt("secret")
	if err != nil {
		t.Fatalf("failed to encrypt: %v", err)
	}
	if encrypted == "secret" {
		t.Error("expected the text to be encrypted")
	}
	if got, err := cipher.Decrypt(encrypted); err != nil || got != "secret" {
		t.Errorf("expected the plaintext, got %q (error: %v)", got, err)
	}

	otherCipher := NewCipher([]byte("another key with 32 characters.."))
	if _, err := otherCipher.Decrypt(encrypted); err == nil {
		t.Error("expected an error with another key")
	}
}
