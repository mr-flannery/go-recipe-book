package accounts

import (
	"context"
	"errors"
	"testing"
	"time"
)

func occupyAllHashSlots(t *testing.T) (release func()) {
	t.Helper()
	for range maxConcurrentHashes {
		hashSlots <- struct{}{}
	}
	return func() {
		for range maxConcurrentHashes {
			<-hashSlots
		}
	}
}

func TestPasswordHashing_WaitsForSlotWhenConcurrencyCapIsReached(t *testing.T) {
	const password = "ValidPassword123!"
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}

	operations := map[string]func() error{
		"hash": func() error {
			_, err := HashPassword(password)
			return err
		},
		"verify": func() error { return VerifyPassword(password, hash) },
	}

	for name, operation := range operations {
		t.Run(name, func(t *testing.T) {
			release := occupyAllHashSlots(t)
			done := make(chan error, 1)
			go func() { done <- operation() }()

			select {
			case <-done:
				release()
				t.Fatal("operation ran although all slots were taken")
			case <-time.After(300 * time.Millisecond):
			}

			release()
			if err := <-done; err != nil {
				t.Errorf("expected success once a slot was free, got %v", err)
			}
		})
	}
}

func TestPasswordHashing_ReturnsContextErrorWhenCancelledWhileWaiting(t *testing.T) {
	const password = "ValidPassword123!"
	hash, err := HashPassword(password)
	if err != nil {
		t.Fatalf("failed to hash password: %v", err)
	}
	defer occupyAllHashSlots(t)()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	if _, err := HashPasswordContext(ctx, password); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("hash: expected deadline exceeded, got %v", err)
	}
	if err := VerifyPasswordContext(ctx, password, hash); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("verify: expected deadline exceeded, got %v", err)
	}
}

func TestPasswordHashing_ReleasesSlotsWhenDone(t *testing.T) {
	for range maxConcurrentHashes + 1 {
		if _, err := HashPassword("ValidPassword123!"); err != nil {
			t.Fatalf("failed to hash password: %v", err)
		}
	}
	if len(hashSlots) != 0 {
		t.Errorf("expected all slots to be released, %d still taken", len(hashSlots))
	}
}
