package mail

import (
	"context"
	"strings"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

type knownUsers []accounts.User

func (k knownUsers) find(matches func(accounts.User) bool) (accounts.User, error) {
	for _, user := range k {
		if matches(user) {
			return user, nil
		}
	}
	return accounts.User{}, domain.ErrNotFound
}

func (k knownUsers) GetUser(_ context.Context, id int) (accounts.User, error) {
	return k.find(func(user accounts.User) bool { return user.ID == id })
}

func (k knownUsers) GetUserByUsername(_ context.Context, username string) (accounts.User, error) {
	return k.find(func(user accounts.User) bool { return user.Username == username })
}

func TestRecipeNotifier_TellsTheRightUserInTheirLanguage(t *testing.T) {
	users := knownUsers{
		{ID: 1, Username: "author", Email: "author@example.com", Language: domain.German},
		{ID: 2, Username: "anna", Email: "anna@example.com"},
		{ID: 3, Username: "boss", Email: "boss@example.com"},
	}
	cake := recipes.Recipe{ID: 7, AuthorID: 1, Title: "Cake"}
	received := func(recipe recipes.Recipe) func(*RecipeNotifier) error {
		return func(n *RecipeNotifier) error {
			return n.ProposalReceived(context.Background(), recipe, recipes.Proposal{ID: 9, ProposerID: 2})
		}
	}
	decided := func(status recipes.ProposalStatus) func(*RecipeNotifier) error {
		return func(n *RecipeNotifier) error {
			return n.ProposalDecided(context.Background(), cake, recipes.Proposal{ID: 9, ProposerID: 2, Status: status})
		}
	}
	for name, tt := range map[string]struct {
		notify        func(*RecipeNotifier) error
		wantRecipient string
		wantContent   []string
	}{
		"received":              {received(cake), "author@example.com", []string{"Hallo author", "anna", "Cake"}},
		"received for orphaned": {received(recipes.Recipe{ID: 8, Title: "Soup"}), "boss@example.com", []string{"Hello boss", "anna", "Soup"}},
		"accepted":              {decided(recipes.ProposalAccepted), "anna@example.com", []string{"Hello anna", "Cake", "accepted"}},
		"rejected":              {decided(recipes.ProposalRejected), "anna@example.com", []string{"Hello anna", "Cake", "rejected"}},
	} {
		t.Run(name, func(t *testing.T) {
			client := &recordingClient{}
			if err := tt.notify(NewRecipeNotifier(client, users, "boss", "https://recipes.example")); err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
			if len(client.sent) != 1 || client.sent[0].email != tt.wantRecipient {
				t.Fatalf("expected one email to %s, got %+v", tt.wantRecipient, client.sent)
			}
			for _, want := range append(tt.wantContent, "https://recipes.example/proposals/9\n") {
				if !strings.Contains(client.sent[0].content, want) {
					t.Errorf("expected %q in %q", want, client.sent[0].content)
				}
			}
		})
	}
}
