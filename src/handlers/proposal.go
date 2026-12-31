package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/logging"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

var proposalMessages = errorMessages{
	notFound:  "This proposal doesn't exist or has been removed.",
	forbidden: "You can only see your own proposals and those for your recipes.",
	failed:    "Failed to load the proposal. Please try again.",
}

func proposalPath(proposalID int) string {
	return fmt.Sprintf("/proposals/%d", proposalID)
}

// proposalFormData turns the form for editing a recipe into one for making or accepting a proposal.
type proposalFormData struct {
	// ID is 0 while the proposal is being made.
	ID      int
	Version string
	// Note is the message of the proposer, or the answer of the author.
	Note      string
	Conflicts []recipes.ProposalField
	// HasImage is true if the author can choose whether to use the proposed image.
	HasImage bool
	UseImage bool
}

func (p proposalFormData) IsNew() bool { return p.ID == 0 }

func readRecipeForm(r *http.Request) (recipes.Draft, error) {
	if err := r.ParseMultipartForm(maxRecipeFormMemory); err != nil {
		logging.AddError(r.Context(), err, "Failed to parse multipart form")
		return recipes.Draft{}, domain.Invalid("Failed to parse form data")
	}
	return parseRecipeForm(r)
}

func newProposalForm(r *http.Request, recipe recipes.Recipe, translation domain.Language, proposal proposalFormData) recipeFormData {
	backURL := originalRecipePath(r, recipe)
	if translation != "" {
		backURL = recipePath(recipe.ID, translation)
	}
	if !proposal.IsNew() {
		backURL = proposalPath(proposal.ID)
	}
	return recipeFormData{
		UserInfo:            auth.GetUserInfoFromContext(r.Context()),
		Recipe:              recipe,
		TranslationLanguage: translation,
		BackURL:             backURL,
		Proposal:            &proposal,
	}
}

// renderRejectedProposalForm keeps what the user entered. The version only becomes that of the
// current recipe once the user knows that it has changed.
func (h *Handler) renderRejectedProposalForm(w http.ResponseWriter, r *http.Request, data recipeFormData, draft recipes.Draft, err error) {
	data.Recipe = draft.ApplyTo(data.Recipe)
	data.Recipe.Tags = recipes.NewTags(draft.TagNames)
	data.CroppedImage = r.FormValue("cropped_image_data")
	data.RemoveImage = draft.RemoveImage
	if !errors.Is(err, recipes.ErrRecipeChanged) {
		data.Proposal.Version = r.FormValue("version")
	}
	data.Proposal.Note = r.FormValue("note")
	data.Proposal.UseImage = usesProposedImage(r)
	h.renderRejectedForm(w, r, "update.gohtml", data, err)
}

func usesProposedImage(r *http.Request) bool { return r.FormValue("use_proposed_image") == "1" }

var proposeMessages = errorMessages{
	notFound:  recipeNotFoundMessage,
	forbidden: "You must be logged in to do this.",
	failed:    "Failed to save the proposal. Please try again.",
}

// GetProposeHandler is for the original if the path contains no language.
func (h *Handler) GetProposeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	translation := domain.Language(r.PathValue("language"))
	recipeID, err := parsePageID(r)
	if err != nil {
		h.renderErrorPage(w, r, err, proposeMessages)
		return
	}
	form, err := h.Recipes.GetProposalForm(ctx, auth.ActorFromContext(ctx), recipeID, translation)
	if err != nil {
		h.renderErrorPage(w, r, err, proposeMessages)
		return
	}
	if form.OpenProposalID != 0 {
		http.Redirect(w, r, proposalPath(form.OpenProposalID), http.StatusSeeOther)
		return
	}
	h.Renderer.RenderPage(w, r, "update.gohtml", newProposalForm(r, form.Recipe, translation, proposalFormData{Version: form.Version}))
}

func (h *Handler) PostProposeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	translation := domain.Language(r.PathValue("language"))
	logging.AddMany(ctx, map[string]any{"action": "proposal.create", "recipe.id": r.PathValue("id"), "translation.language": string(translation)})
	recipeID, err := parsePageID(r)
	if err != nil {
		h.renderErrorPage(w, r, err, proposeMessages)
		return
	}
	draft, err := readRecipeForm(r)
	if err != nil {
		h.renderErrorPage(w, r, err, proposeMessages)
		return
	}

	actor := auth.ActorFromContext(ctx)
	proposalID, err := h.Recipes.Propose(ctx, actor, recipeID, translation, r.FormValue("version"), draft, r.FormValue("note"))
	if errors.Is(err, domain.ErrInvalid) {
		form, loadErr := h.Recipes.GetProposalForm(ctx, actor, recipeID, translation)
		if loadErr != nil {
			h.renderErrorPage(w, r, loadErr, proposeMessages)
			return
		}
		data := newProposalForm(r, form.Recipe, translation, proposalFormData{Version: form.Version})
		h.renderRejectedProposalForm(w, r, data, draft, err)
		return
	}
	if err != nil {
		h.renderErrorPage(w, r, err, proposeMessages)
		return
	}
	logging.Add(ctx, "proposal.id", proposalID)
	http.Redirect(w, r, proposalPath(proposalID), http.StatusSeeOther)
}

type ProposalListData struct {
	UserInfo  *auth.UserInfo
	Proposals []recipes.ProposalListItem
	// IsOwn is true for the proposals that the user has made.
	IsOwn bool
	ListPage
}

func (h *Handler) ListProposalsHandler(w http.ResponseWriter, r *http.Request) {
	h.listProposals(w, r, false)
}

func (h *Handler) ListOwnProposalsHandler(w http.ResponseWriter, r *http.Request) {
	h.listProposals(w, r, true)
}

func (h *Handler) listProposals(w http.ResponseWriter, r *http.Request, isOwn bool) {
	ctx := r.Context()
	page := pageFromQuery(r)
	const pageSize = 50

	list := h.Recipes.ListProposalsToReview
	if isOwn {
		list = h.Recipes.ListOwnProposals
	}
	proposals, err := list(ctx, auth.ActorFromContext(ctx), page, pageSize)
	if err != nil {
		h.renderErrorPage(w, r, err, errorMessages{forbidden: "You must be logged in to do this.", failed: "Failed to load the proposals. Please try again."})
		return
	}
	h.Renderer.RenderPage(w, r, "proposals.gohtml", ProposalListData{
		UserInfo:  auth.GetUserInfoFromContext(ctx),
		Proposals: proposals.Proposals,
		IsOwn:     isOwn,
		ListPage:  newListPage(page, pageSize, proposals.Total),
	})
}

func (h *Handler) ViewProposalHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.AddMany(ctx, map[string]any{"action": "proposal.view", "proposal.id": r.PathValue("id")})
	proposalID, err := parsePageID(r)
	if err != nil {
		h.renderErrorPage(w, r, err, proposalMessages)
		return
	}
	view, err := h.Recipes.ViewProposal(ctx, auth.ActorFromContext(ctx), proposalID)
	if err != nil {
		h.renderErrorPage(w, r, err, proposalMessages)
		return
	}
	h.Renderer.RenderPage(w, r, "proposal.gohtml", struct {
		UserInfo *auth.UserInfo
		recipes.ProposalView
	}{auth.GetUserInfoFromContext(ctx), view})
}

func (h *Handler) ProposalImageHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.AddMany(ctx, map[string]any{"action": "proposal.image", "proposal.id": r.PathValue("id")})
	proposalID, err := parsePageID(r)
	if err != nil {
		respondImageError(ctx, w, err)
		return
	}
	image, err := h.Recipes.GetProposalImage(ctx, auth.ActorFromContext(ctx), proposalID)
	if errors.Is(err, domain.ErrForbidden) {
		err = domain.ErrNotFound
	}
	if err != nil {
		respondImageError(ctx, w, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("Content-Type", image.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(image.Data))
}

// handleProposalFailure leads back to a proposal that was closed in the meantime, where the user can
// see what happened to it.
func (h *Handler) handleProposalFailure(w http.ResponseWriter, r *http.Request, proposalID int, err error) {
	if errors.Is(err, recipes.ErrProposalClosed) {
		http.Redirect(w, r, proposalPath(proposalID), http.StatusSeeOther)
		return
	}
	h.renderErrorPage(w, r, err, errorMessages{notFound: proposalMessages.notFound, forbidden: proposalMessages.forbidden, failed: "Failed to save your decision. Please try again."})
}

func newAcceptForm(r *http.Request, review recipes.ProposalReview) recipeFormData {
	data := newProposalForm(r, review.Merged, review.Proposal.Translation, proposalFormData{
		ID:        review.Proposal.ID,
		Version:   review.Version,
		Conflicts: review.Conflicts,
		HasImage:  review.Proposal.ReplacesImage(),
		UseImage:  true,
	})
	data.RemoveImage = review.Proposal.RemovesImage()
	return data
}

func (h *Handler) GetAcceptProposalHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	proposalID, err := parsePageID(r)
	if err != nil {
		h.renderErrorPage(w, r, err, proposalMessages)
		return
	}
	review, err := h.Recipes.GetProposalReview(ctx, auth.ActorFromContext(ctx), proposalID)
	if err != nil {
		h.handleProposalFailure(w, r, proposalID, err)
		return
	}
	h.Renderer.RenderPage(w, r, "update.gohtml", newAcceptForm(r, review))
}

func (h *Handler) PostAcceptProposalHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.AddMany(ctx, map[string]any{"action": "proposal.accept", "proposal.id": r.PathValue("id")})
	proposalID, err := parsePageID(r)
	if err != nil {
		h.renderErrorPage(w, r, err, proposalMessages)
		return
	}
	draft, err := readRecipeForm(r)
	if err != nil {
		h.renderErrorPage(w, r, err, proposalMessages)
		return
	}

	actor := auth.ActorFromContext(ctx)
	proposal, err := h.Recipes.AcceptProposal(ctx, actor, proposalID, r.FormValue("version"), draft, usesProposedImage(r), r.FormValue("note"))
	if errors.Is(err, domain.ErrInvalid) && !errors.Is(err, recipes.ErrProposalClosed) {
		review, loadErr := h.Recipes.GetProposalReview(ctx, actor, proposalID)
		if loadErr != nil {
			h.handleProposalFailure(w, r, proposalID, loadErr)
			return
		}
		h.renderRejectedProposalForm(w, r, newAcceptForm(r, review), draft, err)
		return
	}
	if err != nil {
		h.handleProposalFailure(w, r, proposalID, err)
		return
	}
	logging.Add(ctx, "recipe.id", proposal.RecipeID)
	path := recipePath(proposal.RecipeID, proposal.Translation)
	if proposal.IsForOriginal() {
		path = originalRecipePath(r, draft.ApplyTo(recipes.Recipe{ID: proposal.RecipeID}))
	}
	http.Redirect(w, r, path, http.StatusSeeOther)
}

func (h *Handler) RejectProposalHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.AddMany(ctx, map[string]any{"action": "proposal.reject", "proposal.id": r.PathValue("id")})
	proposalID, err := parsePageID(r)
	if err == nil {
		err = h.Recipes.RejectProposal(ctx, auth.ActorFromContext(ctx), proposalID, r.FormValue("note"))
	}
	if err != nil {
		h.handleProposalFailure(w, r, proposalID, err)
		return
	}
	http.Redirect(w, r, proposalPath(proposalID), http.StatusSeeOther)
}

func (h *Handler) WithdrawProposalHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.AddMany(ctx, map[string]any{"action": "proposal.withdraw", "proposal.id": r.PathValue("id")})
	proposalID, err := parsePageID(r)
	if err == nil {
		err = h.Recipes.WithdrawProposal(ctx, auth.ActorFromContext(ctx), proposalID)
	}
	if err != nil {
		h.handleProposalFailure(w, r, proposalID, err)
		return
	}
	http.Redirect(w, r, proposalPath(proposalID), http.StatusSeeOther)
}
