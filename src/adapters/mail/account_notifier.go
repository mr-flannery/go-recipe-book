package mail

import (
	"context"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/i18n"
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
	return SendNewRegistrationNotification(inLanguageOf(ctx, admin.Language), n.client, admin.Email, admin.Username, request.Username, request.Email, approvalURL)
}

func (n *AccountNotifier) RegistrationApproved(ctx context.Context, request accounts.RegistrationRequest) error {
	return SendRegistrationApprovedNotification(inLanguageOf(ctx, request.Language), n.client, request.Email, request.Username, n.baseURL+"/login")
}

func (n *AccountNotifier) PasswordResetRequested(ctx context.Context, user accounts.User, token string) error {
	return SendPasswordResetEmail(inLanguageOf(ctx, user.Language), n.client, user.Email, user.Username, n.baseURL+"/reset-password?token="+token)
}

// inLanguageOf keeps the language of the request if the recipient hasn't chosen one.
func inLanguageOf(ctx context.Context, recipient domain.Language) context.Context {
	if recipient == "" {
		return ctx
	}
	return i18n.WithLanguage(ctx, recipient)
}
