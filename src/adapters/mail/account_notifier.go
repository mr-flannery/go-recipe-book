package mail

import (
	"context"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
)

// AccountNotifier implements accounts.Notifier.
type AccountNotifier struct {
	client  MailClient
	baseURL string
}

// NewAccountNotifier uses baseURL for the links in its emails.
func NewAccountNotifier(client MailClient, baseURL string) *AccountNotifier {
	return &AccountNotifier{client: client, baseURL: baseURL}
}

func (n *AccountNotifier) RegistrationRequested(ctx context.Context, admin accounts.Contact, request accounts.RegistrationRequest) error {
	approvalURL := n.baseURL + "/admin/registrations"
	return SendNewRegistrationNotification(ctx, n.client, admin.Email, admin.Username, request.Username, request.Email, approvalURL)
}

func (n *AccountNotifier) RegistrationApproved(ctx context.Context, request accounts.RegistrationRequest) error {
	return SendRegistrationApprovedNotification(ctx, n.client, request.Email, request.Username, n.baseURL+"/login")
}

func (n *AccountNotifier) PasswordResetRequested(ctx context.Context, user accounts.User, token string) error {
	return SendPasswordResetEmail(ctx, n.client, user.Email, user.Username, n.baseURL+"/reset-password?token="+token)
}
