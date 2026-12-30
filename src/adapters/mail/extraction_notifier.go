package mail

import (
	"context"
	"fmt"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
)

// ExtractionNotifier implements extraction.Notifier.
type ExtractionNotifier struct {
	client  MailClient
	baseURL string
}

// NewExtractionNotifier uses baseURL for the links in its emails.
func NewExtractionNotifier(client MailClient, baseURL string) *ExtractionNotifier {
	return &ExtractionNotifier{client: client, baseURL: baseURL}
}

func (n *ExtractionNotifier) ExtractionSucceeded(ctx context.Context, user accounts.User, recipeID int, recipeTitle string) error {
	recipeURL := fmt.Sprintf("%s/recipes/%d", n.baseURL, recipeID)
	return SendExtractionSuccessNotification(inLanguageOf(ctx, user.Language), n.client, user.Email, user.Username, recipeTitle, recipeURL)
}

func (n *ExtractionNotifier) ExtractionFailed(ctx context.Context, user accounts.User, jobID int, errorMessage string) error {
	jobURL := fmt.Sprintf("%s/account/jobs/%d", n.baseURL, jobID)
	return SendExtractionFailureNotification(inLanguageOf(ctx, user.Language), n.client, user.Email, user.Username, errorMessage, jobURL)
}
