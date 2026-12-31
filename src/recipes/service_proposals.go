package recipes

import (
	"context"
	"errors"
	"log/slog"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

// ErrProposalClosed is returned when changing a proposal that was accepted, rejected or withdrawn.
var ErrProposalClosed = domain.Invalid("This proposal is no longer open")

// ErrRecipeChanged is returned if the recipe is no longer in the state that a form was filled with.
var ErrRecipeChanged = domain.Invalid("The recipe has been changed since you opened this page. Your version below doesn't contain those changes. Compare it with the current recipe, then submit it again")

// ErrAlreadyProposed is returned if the user has an open proposal for the same recipe or translation.
var ErrAlreadyProposed = domain.Invalid("You already have an open proposal for this recipe. Withdraw it before you submit another one")

var (
	errProposesToOneself   = domain.Forbidden("You can edit this recipe yourself, so there is no need to propose changes.")
	errProposesNothing     = domain.Invalid("You haven't changed anything yet")
	errTranslationDeleted  = domain.Invalid("The translation that this proposal is for doesn't exist anymore, so it can't be accepted.")
	errOnlyReviewerDecides = domain.Forbidden("Only the author of the recipe can decide on this proposal.")
	errOnlyProposerDoes    = domain.Forbidden("Only the user who made this proposal can withdraw it.")
)

// ProposalForm is what a user edits to make or accept a proposal.
type ProposalForm struct {
	// Recipe has the texts of the translation if the proposal is for one.
	Recipe Recipe
	// Version identifies the state of the recipe that the form is filled with.
	Version string
	// OpenProposalID is the actor's open proposal, which must be closed before making another one.
	// It is 0 if there is none.
	OpenProposalID int
}

// getProposalTarget returns the recipe with its tags, or with the texts of the translation. It
// returns domain.ErrNotFound if there is no such translation.
func (s *Service) getProposalTarget(ctx context.Context, recipe Recipe, translation domain.Language) (Recipe, ProposalContent, error) {
	if translation != "" {
		recipe, err := s.withTranslation(ctx, recipe, translation)
		return recipe, newProposalContent(recipe, translation), err
	}
	tags, err := s.repo.GetTags(ctx, recipe.ID)
	if err != nil {
		return Recipe{}, ProposalContent{}, err
	}
	recipe.Tags = tags[recipe.ID]
	return recipe, newProposalContent(recipe, ""), nil
}

func (s *Service) getProposable(ctx context.Context, actor domain.Actor, recipeID int, translation domain.Language) (Recipe, ProposalContent, error) {
	if actor.IsAnonymous() {
		return Recipe{}, ProposalContent{}, domain.ErrForbidden
	}
	recipe, err := s.getRecipe(ctx, recipeID)
	if err != nil {
		return Recipe{}, ProposalContent{}, err
	}
	if recipe.CanBeEditedBy(actor) {
		return Recipe{}, ProposalContent{}, errProposesToOneself
	}
	return s.getProposalTarget(ctx, recipe, translation)
}

// GetProposalForm returns the current state of the recipe or translation. Every user can propose
// changes to the recipes of others. The translation is empty for the original.
func (s *Service) GetProposalForm(ctx context.Context, actor domain.Actor, recipeID int, translation domain.Language) (ProposalForm, error) {
	recipe, content, err := s.getProposable(ctx, actor, recipeID, translation)
	if err != nil {
		return ProposalForm{}, err
	}
	proposals, err := s.listOpenProposals(ctx, actor, recipe)
	return ProposalForm{
		Recipe:         recipe,
		Version:        content.version(),
		OpenProposalID: openProposalOf(actor, proposals, translation),
	}, err
}

// Propose saves a proposal and tells the author. The version is that of the form, because the
// difference to a newer one would look as if the user wanted to undo the author's changes.
func (s *Service) Propose(ctx context.Context, actor domain.Actor, recipeID int, translation domain.Language, version string, draft Draft, message string) (int, error) {
	recipe, base, err := s.getProposable(ctx, actor, recipeID, translation)
	if err != nil {
		return 0, err
	}
	draft = draft.trimmed()
	if translation != "" {
		draft = draft.onlyTexts()
	}
	if err := s.validateDraft(draft); err != nil {
		return 0, err
	}
	if base.version() != version {
		return 0, ErrRecipeChanged
	}
	proposal := newProposal(actor, recipe, translation, base, draft, message, s.now())
	if proposal.isEmpty() {
		return 0, errProposesNothing
	}
	if proposal.ID, err = s.repo.InsertProposal(ctx, proposal, draft.Image); err != nil {
		return 0, err
	}
	// The proposal is saved, so the author is told even if the client has disconnected.
	if err := s.notifier.ProposalReceived(context.WithoutCancel(ctx), recipe, proposal); err != nil {
		slog.ErrorContext(ctx, "Failed to notify author of proposal", "proposal_id", proposal.ID, "error", err)
	}
	return proposal.ID, nil
}

// getProposal returns the proposal with its original recipe if the actor may see it.
func (s *Service) getProposal(ctx context.Context, actor domain.Actor, proposalID int) (Proposal, Recipe, error) {
	proposal, err := s.repo.GetProposal(ctx, proposalID)
	if err != nil {
		return Proposal{}, Recipe{}, &domain.LookupError{Err: err}
	}
	recipe, err := s.getRecipe(ctx, proposal.RecipeID)
	if err != nil {
		return Proposal{}, Recipe{}, err
	}
	if !proposal.canBeSeenBy(actor, recipe) {
		return Proposal{}, Recipe{}, domain.ErrForbidden
	}
	return proposal, recipe, nil
}

type ProposalView struct {
	Proposal
	// Recipe is the original in its current state.
	Recipe Recipe
	// Changes are what accepting the proposal would change now, or what was proposed if it is closed.
	Changes []ProposalChange
	// Conflicts are fields that the author has changed since the proposal was made.
	Conflicts []ProposalField
	// IsObsolete is true if the translation that should change was deleted.
	IsObsolete  bool
	CanReview   bool
	CanWithdraw bool
}

func (v ProposalView) CanAccept() bool { return v.CanReview && !v.IsObsolete }

func (s *Service) ViewProposal(ctx context.Context, actor domain.Actor, proposalID int) (ProposalView, error) {
	proposal, recipe, err := s.getProposal(ctx, actor, proposalID)
	if err != nil {
		return ProposalView{}, err
	}
	view := ProposalView{Proposal: proposal, Recipe: recipe, Changes: proposal.Base.changesTo(proposal.Proposed)}
	if !proposal.IsOpen() {
		return view, nil
	}
	view.CanReview = recipe.CanBeEditedBy(actor)
	view.CanWithdraw = actor.Is(proposal.ProposerID)

	_, current, err := s.getProposalTarget(ctx, recipe, proposal.Translation)
	if errors.Is(err, domain.ErrNotFound) {
		view.IsObsolete = true
		return view, nil
	}
	if err != nil {
		return ProposalView{}, err
	}
	view.Changes = current.changesTo(proposal.mergedInto(current))
	view.Conflicts = proposal.conflictsWith(current)
	return view, nil
}

// GetProposalImage returns domain.ErrNotFound if the proposal contains no new image.
func (s *Service) GetProposalImage(ctx context.Context, actor domain.Actor, proposalID int) (ServableImage, error) {
	proposal, _, err := s.getProposal(ctx, actor, proposalID)
	if err != nil {
		return ServableImage{}, err
	}
	data, err := s.repo.GetProposalImage(ctx, proposalID)
	return s.servable(ctx, proposal.RecipeID, RecipeImage{Data: data, UpdatedAt: proposal.CreatedAt}, err)
}

// getReviewable returns an open proposal that the actor may decide on.
func (s *Service) getReviewable(ctx context.Context, actor domain.Actor, proposalID int) (Proposal, Recipe, error) {
	proposal, recipe, err := s.getProposal(ctx, actor, proposalID)
	if err != nil {
		return Proposal{}, Recipe{}, err
	}
	if !recipe.CanBeEditedBy(actor) {
		return Proposal{}, Recipe{}, errOnlyReviewerDecides
	}
	if !proposal.IsOpen() {
		return Proposal{}, Recipe{}, ErrProposalClosed
	}
	return proposal, recipe, nil
}

type ProposalReview struct {
	Proposal Proposal
	// Merged is the current recipe with the changes of the proposal, except for its image.
	Merged Recipe
	// Version identifies the state of the recipe before the changes.
	Version string
	// Conflicts are fields that the author has changed since the proposal was made.
	Conflicts []ProposalField
	current   Recipe
}

// GetProposalReview returns what the author needs to adjust and accept a proposal.
func (s *Service) GetProposalReview(ctx context.Context, actor domain.Actor, proposalID int) (ProposalReview, error) {
	proposal, recipe, err := s.getReviewable(ctx, actor, proposalID)
	if err != nil {
		return ProposalReview{}, err
	}
	target, content, err := s.getProposalTarget(ctx, recipe, proposal.Translation)
	if errors.Is(err, domain.ErrNotFound) {
		return ProposalReview{}, errTranslationDeleted
	}
	if err != nil {
		return ProposalReview{}, err
	}
	return ProposalReview{
		Proposal:  proposal,
		Merged:    proposal.mergedInto(content).applyTo(target, proposal.Translation),
		Version:   content.version(),
		Conflicts: proposal.conflictsWith(content),
		current:   target,
	}, nil
}

// AcceptProposal saves the draft, which is the proposal with the author's adjustments. The draft
// has no image if the author wants to take over the one of the proposal.
func (s *Service) AcceptProposal(ctx context.Context, actor domain.Actor, proposalID int, version string, draft Draft, useProposedImage bool, answer string) (Proposal, error) {
	review, err := s.GetProposalReview(ctx, actor, proposalID)
	if err != nil {
		return Proposal{}, err
	}
	proposal, recipe := review.Proposal, review.current
	if err := draft.trimmed().validate(); err != nil {
		return Proposal{}, err
	}
	if review.Version != version {
		return Proposal{}, ErrRecipeChanged
	}
	if useProposedImage && proposal.ReplacesImage() && len(draft.Image) == 0 {
		if draft.Image, err = s.repo.GetProposalImage(ctx, proposalID); err != nil {
			return Proposal{}, err
		}
	}

	proposal = proposal.closed(ProposalAccepted, answer, s.now())
	closeProposal := func(tx Repository) error { return closeOpenProposal(ctx, tx, proposal) }
	if proposal.IsForOriginal() {
		err = s.update(ctx, recipe, draft, closeProposal)
	} else {
		err = s.updateTranslation(ctx, recipe.ID, proposal.Translation, draft, closeProposal)
	}
	if err != nil {
		return Proposal{}, err
	}
	s.notifyProposer(ctx, proposal)
	return proposal, nil
}

func (s *Service) RejectProposal(ctx context.Context, actor domain.Actor, proposalID int, answer string) error {
	proposal, _, err := s.getReviewable(ctx, actor, proposalID)
	if err != nil {
		return err
	}
	proposal = proposal.closed(ProposalRejected, answer, s.now())
	if err := closeOpenProposal(ctx, s.repo, proposal); err != nil {
		return err
	}
	s.notifyProposer(ctx, proposal)
	return nil
}

func (s *Service) WithdrawProposal(ctx context.Context, actor domain.Actor, proposalID int) error {
	proposal, _, err := s.getProposal(ctx, actor, proposalID)
	if err != nil {
		return err
	}
	if !actor.Is(proposal.ProposerID) {
		return errOnlyProposerDoes
	}
	return closeOpenProposal(ctx, s.repo, proposal.closed(ProposalWithdrawn, "", s.now()))
}

// closeOpenProposal makes sure that only the first of several decisions counts.
func closeOpenProposal(ctx context.Context, repo Repository, proposal Proposal) error {
	wasOpen, err := repo.CloseOpenProposal(ctx, proposal)
	if err == nil && !wasOpen {
		err = ErrProposalClosed
	}
	return err
}

func (s *Service) notifyProposer(ctx context.Context, proposal Proposal) {
	ctx = context.WithoutCancel(ctx)
	recipe, err := s.repo.GetRecipe(ctx, proposal.RecipeID)
	if err == nil {
		err = s.notifier.ProposalDecided(ctx, recipe, proposal)
	}
	if err != nil {
		slog.ErrorContext(ctx, "Failed to notify proposer of decision", "proposal_id", proposal.ID, "error", err)
	}
}

type ProposalPage struct {
	Proposals []ProposalListItem
	// Total counts the proposals on all pages.
	Total int
}

// ListProposalsToReview returns the proposals for the actor's recipes, open ones first.
func (s *Service) ListProposalsToReview(ctx context.Context, actor domain.Actor, page, pageSize int) (ProposalPage, error) {
	return s.listProposals(ctx, actor, proposalsToReview(actor), page, pageSize)
}

// ListOwnProposals returns the proposals that the actor has made, open ones first.
func (s *Service) ListOwnProposals(ctx context.Context, actor domain.Actor, page, pageSize int) (ProposalPage, error) {
	return s.listProposals(ctx, actor, ProposalFilter{ProposerID: actor.UserID}, page, pageSize)
}

func (s *Service) listProposals(ctx context.Context, actor domain.Actor, filter ProposalFilter, page, pageSize int) (ProposalPage, error) {
	if actor.IsAnonymous() {
		return ProposalPage{}, domain.ErrForbidden
	}
	total, err := s.repo.CountProposals(ctx, filter)
	if err != nil {
		return ProposalPage{}, err
	}
	proposals, err := s.repo.ListProposals(ctx, filter, pageSize, (page-1)*pageSize)
	return ProposalPage{Proposals: proposals, Total: total}, err
}

// CountProposalsToReview counts the open proposals that are waiting for the actor.
func (s *Service) CountProposalsToReview(ctx context.Context, actor domain.Actor) (int, error) {
	if actor.IsAnonymous() {
		return 0, nil
	}
	filter := proposalsToReview(actor)
	filter.OnlyOpen = true
	return s.repo.CountProposals(ctx, filter)
}

const maxShownRecipeProposals = 20

// listOpenProposals returns the open proposals for a recipe that the actor may see.
func (s *Service) listOpenProposals(ctx context.Context, actor domain.Actor, recipe Recipe) ([]ProposalListItem, error) {
	if actor.IsAnonymous() {
		return nil, nil
	}
	filter := ProposalFilter{RecipeID: recipe.ID, OnlyOpen: true}
	if !recipe.CanBeEditedBy(actor) {
		filter.ProposerID = actor.UserID
	}
	return s.repo.ListProposals(ctx, filter, maxShownRecipeProposals, 0)
}

// openProposalOf returns the ID of the actor's proposal for the original or the translation, or 0.
func openProposalOf(actor domain.Actor, openProposals []ProposalListItem, translation domain.Language) int {
	for _, proposal := range openProposals {
		if actor.Is(proposal.ProposerID) && proposal.Translation == translation {
			return proposal.ID
		}
	}
	return 0
}

// GetProposalsInvolving returns the proposals that the user has made, and those for the user's
// recipes that have an answer.
func (s *Service) GetProposalsInvolving(ctx context.Context, userID int) ([]Proposal, error) {
	return s.repo.GetProposalsInvolving(ctx, userID)
}
