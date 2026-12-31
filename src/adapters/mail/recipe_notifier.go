package mail

import (
	"context"
	"fmt"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

// Users is implemented by postgres.AccountRepository.
type Users interface {
	GetUser(ctx context.Context, id int) (accounts.User, error)
	GetUserByUsername(ctx context.Context, username string) (accounts.User, error)
}

// RecipeNotifier implements recipes.Notifier.
type RecipeNotifier struct {
	client  MailClient
	users   Users
	admin   string
	baseURL string
}

// NewRecipeNotifier uses baseURL for the links in its emails. The user with the name admin is told
// about recipes that have no author.
func NewRecipeNotifier(client MailClient, users Users, admin, baseURL string) *RecipeNotifier {
	return &RecipeNotifier{client: client, users: users, admin: admin, baseURL: baseURL}
}

func (n *RecipeNotifier) proposalURL(proposal recipes.Proposal) string {
	return fmt.Sprintf("%s/proposals/%d", n.baseURL, proposal.ID)
}

func (n *RecipeNotifier) ProposalReceived(ctx context.Context, recipe recipes.Recipe, proposal recipes.Proposal) error {
	var reviewer accounts.User
	var err error
	if recipe.AuthorID == 0 {
		reviewer, err = n.users.GetUserByUsername(ctx, n.admin)
	} else {
		reviewer, err = n.users.GetUser(ctx, recipe.AuthorID)
	}
	if err != nil {
		return err
	}
	proposer, err := n.users.GetUser(ctx, proposal.ProposerID)
	if err != nil {
		return err
	}
	return SendProposalReceivedNotification(inLanguageOf(ctx, reviewer.Language), n.client, reviewer.Email, reviewer.Username, proposer.Username, recipe.Title, n.proposalURL(proposal))
}

func (n *RecipeNotifier) ProposalDecided(ctx context.Context, recipe recipes.Recipe, proposal recipes.Proposal) error {
	proposer, err := n.users.GetUser(ctx, proposal.ProposerID)
	if err != nil {
		return err
	}
	ctx = inLanguageOf(ctx, proposer.Language)
	if proposal.IsAccepted() {
		return SendProposalAcceptedNotification(ctx, n.client, proposer.Email, proposer.Username, recipe.Title, n.proposalURL(proposal))
	}
	return SendProposalRejectedNotification(ctx, n.client, proposer.Email, proposer.Username, recipe.Title, n.proposalURL(proposal))
}
