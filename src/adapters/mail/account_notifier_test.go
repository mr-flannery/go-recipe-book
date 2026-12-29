package mail

import (
	"context"
	"strings"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
)

type sentEmail struct{ email, name, subject, content string }

type recordingClient struct{ sent []sentEmail }

func (c *recordingClient) SendEmail(_ context.Context, email, name, subject, content string) error {
	c.sent = append(c.sent, sentEmail{email, name, subject, content})
	return nil
}

func TestAccountNotifier_SendsEmailsWithLinks(t *testing.T) {
	ctx := context.Background()
	request := accounts.RegistrationRequest{Username: "newuser", Email: "new@example.com"}
	tests := map[string]struct {
		notify        func(*AccountNotifier) error
		wantRecipient string
		wantContent   []string
	}{
		"registration requested": {
			func(n *AccountNotifier) error {
				return n.RegistrationRequested(ctx, accounts.Contact{Username: "boss", Email: "boss@example.com"}, request)
			},
			"boss@example.com", []string{"Hello boss", "newuser", "new@example.com", "https://recipes.example/admin/registrations"},
		},
		"registration approved": {
			func(n *AccountNotifier) error { return n.RegistrationApproved(ctx, request) },
			"new@example.com", []string{"Hello newuser", "https://recipes.example/login"},
		},
		"password reset": {
			func(n *AccountNotifier) error {
				return n.PasswordResetRequested(ctx, accounts.User{Username: "member", Email: "member@example.com"}, "abc123")
			},
			"member@example.com", []string{"Hello member", "https://recipes.example/reset-password?token=abc123\n"},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			client := &recordingClient{}
			if err := tt.notify(NewAccountNotifier(client, "https://recipes.example")); err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if len(client.sent) != 1 || client.sent[0].email != tt.wantRecipient {
				t.Fatalf("expected one email to %s, got %+v", tt.wantRecipient, client.sent)
			}
			for _, want := range tt.wantContent {
				if !strings.Contains(client.sent[0].content, want) {
					t.Errorf("expected %q in %q", want, client.sent[0].content)
				}
			}
		})
	}
}
