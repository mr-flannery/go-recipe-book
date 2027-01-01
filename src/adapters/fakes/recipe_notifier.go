package fakes

import (
	"context"

	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

// RecipeNotifier implements recipes.Notifier and records the proposals.
type RecipeNotifier struct {
	Received []recipes.Proposal
	Decided  []recipes.Proposal
	Err      error
}

func (n *RecipeNotifier) ProposalReceived(_ context.Context, _ recipes.Recipe, proposal recipes.Proposal) error {
	n.Received = append(n.Received, proposal)
	return n.Err
}

func (n *RecipeNotifier) ProposalDecided(_ context.Context, _ recipes.Recipe, proposal recipes.Proposal) error {
	n.Decided = append(n.Decided, proposal)
	return n.Err
}
