package handlers

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/i18n"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

func openProposal() recipes.Proposal {
	content := func(title string) recipes.ProposalContent {
		return recipes.ProposalContent{Texts: recipes.Texts{Title: title, IngredientsMD: "- flour", InstructionsMD: "Bake the dough"}}
	}
	return recipes.Proposal{
		ID: 3, RecipeID: 7, ProposerID: 2, ProposerName: "anna", Status: recipes.ProposalOpen, ImageChange: recipes.ImageKept,
		Message: "Typo", Base: content("Cake"), Proposed: content("Pie"),
	}
}

func proposalRepo(proposal recipes.Proposal) *fakes.RecipeRepository {
	repo := translatedRecipeRepo(false)
	repo.GetProposalFunc = func(context.Context, int) (recipes.Proposal, error) { return proposal, nil }
	return repo
}

func proposalRequest(method string, form url.Values, userID int) *http.Request {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for name := range form {
		writer.WriteField(name, form.Get(name))
	}
	writer.Close()
	req := httptest.NewRequest(method, "/", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.SetPathValue("id", "7")
	return withUser(req, userID, "user")
}

func expectRedirect(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != want {
		t.Errorf("expected a redirect to %s, got %d to %q", want, rec.Code, rec.Header().Get("Location"))
	}
}

var versionField = regexp.MustCompile(`name="version" value="(\w+)"`)

func formVersion(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	match := versionField.FindStringSubmatch(rec.Body.String())
	if match == nil {
		t.Fatalf("expected a version in %s", rec.Body.String())
	}
	return match[1]
}

func TestViewRecipeHandler_OffersProposalsOnlyToUsersWhoCanNotEdit(t *testing.T) {
	repo := translatedRecipeRepo(false)
	repo.ListProposalsFunc = func(context.Context, recipes.ProposalFilter, int, int) ([]recipes.ProposalListItem, error) {
		return []recipes.ProposalListItem{{ID: 3, ProposerName: "anna"}}, nil
	}
	h := translationHandler(repo)
	view := func(target string, userID int) *httptest.ResponseRecorder {
		req := translationRequest("GET", target, domain.English)
		if userID != 0 {
			req = withUser(req, userID, "user")
		}
		rec := httptest.NewRecorder()
		h.ViewRecipeHandler(rec, req)
		return rec
	}
	expectBody(t, view("/recipes/7", 2), []string{`href="/recipes/7/propose"`, `href="/proposals/3"`}, []string{"/update"})
	expectBody(t, view("/recipes/7?lang=de", 2), []string{`href="/recipes/7/translations/de/propose"`}, nil)
	expectBody(t, view("/recipes/7", 1), []string{`href="/recipes/7/update"`, `href="/proposals/3"`}, []string{"/propose\""})
	expectBody(t, view("/recipes/7", 0), nil, []string{"/propose\"", "/proposals"})
}

func TestProposeHandlers_SaveProposalAndKeepInputWhenItIsRejected(t *testing.T) {
	repo := translatedRecipeRepo(false)
	recipe := englishRecipe
	repo.GetRecipeFunc = func(context.Context, int) (recipes.Recipe, error) { return recipe, nil }
	var saved recipes.Proposal
	repo.InsertProposalFunc = func(_ context.Context, proposal recipes.Proposal, _ []byte) (int, error) {
		saved = proposal
		return 3, nil
	}
	h := translationHandler(repo)

	rec := httptest.NewRecorder()
	h.GetProposeHandler(rec, proposalRequest("GET", nil, 2))
	expectBody(t, rec, []string{"Propose Changes", `value="Cake"`, "Submit proposal", `name="note"`, `name="image"`}, []string{"Edit Recipe"})
	version := formVersion(t, rec)

	form := url.Values{"title": {"Pie"}, "ingredients": {"- flour"}, "instructions": {"Bake"}, "tags": {"sweet"}, "note": {"My note"}, "version": {version}}
	recipe.PrepTime = 15
	rec = httptest.NewRecorder()
	h.PostProposeHandler(rec, proposalRequest("POST", form, 2))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}
	expectBody(t, rec, []string{"The recipe has been changed since", `value="Pie"`, "My note", "sweet"}, nil)
	newVersion := formVersion(t, rec)
	if newVersion == version {
		t.Error("expected the form to get the new version")
	}

	form.Set("title", "")
	rec = httptest.NewRecorder()
	h.PostProposeHandler(rec, proposalRequest("POST", form, 2))
	if got := formVersion(t, rec); got != version {
		t.Error("expected the form to keep the outdated version until the user knows about the change")
	}

	form.Set("title", "Pie")
	form.Set("version", newVersion)
	rec = httptest.NewRecorder()
	h.PostProposeHandler(rec, proposalRequest("POST", form, 2))
	expectRedirect(t, rec, "/proposals/3")
	if saved.Proposed.Title != "Pie" || saved.Message != "My note" || saved.ProposerID != 2 {
		t.Errorf("unexpected proposal %+v", saved)
	}
}

func TestProposeHandlers_LeadToOpenProposal(t *testing.T) {
	repo := translatedRecipeRepo(false)
	repo.ListProposalsFunc = func(context.Context, recipes.ProposalFilter, int, int) ([]recipes.ProposalListItem, error) {
		return []recipes.ProposalListItem{{ID: 3, ProposerID: 2, ProposerName: "anna"}}, nil
	}
	repo.InsertProposalFunc = func(context.Context, recipes.Proposal, []byte) (int, error) { return 0, recipes.ErrAlreadyProposed }
	h := translationHandler(repo)

	rec := httptest.NewRecorder()
	h.ViewRecipeHandler(rec, withUser(translationRequest("GET", "/recipes/7", domain.English), 2, "user"))
	expectBody(t, rec, []string{`href="/proposals/3" class="btn primary"`, "View your proposal"}, []string{"/propose\""})

	rec = httptest.NewRecorder()
	h.GetProposeHandler(rec, proposalRequest("GET", nil, 2))
	expectRedirect(t, rec, "/proposals/3")

	repo.ListProposalsFunc = nil
	rec = httptest.NewRecorder()
	h.GetProposeHandler(rec, proposalRequest("GET", nil, 2))
	form := url.Values{"title": {"Pie"}, "ingredients": {"- flour"}, "instructions": {"Bake"}, "version": {formVersion(t, rec)}}
	rec = httptest.NewRecorder()
	h.PostProposeHandler(rec, proposalRequest("POST", form, 2))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}
	expectBody(t, rec, []string{"You already have an open proposal for this recipe", `value="Pie"`}, nil)
}

func TestGetProposeHandler_ShowsOnlyTextsOfTranslation(t *testing.T) {
	h := translationHandler(translatedRecipeRepo(false))
	req := proposalRequest("GET", nil, 2)
	req.SetPathValue("language", "de")
	rec := httptest.NewRecorder()

	h.GetProposeHandler(rec, req)

	expectBody(t, rec, []string{`value="Kuchen"`, "You are proposing changes to the translation: German.", `href="/recipes/7?lang=de"`}, []string{`name="preptime"`, `name="image"`})
}

func TestProposeHandlers_RejectAuthor(t *testing.T) {
	h := translationHandler(translatedRecipeRepo(false))
	rec := httptest.NewRecorder()

	h.GetProposeHandler(rec, proposalRequest("GET", nil, 1))

	if rec.Code != http.StatusForbidden {
		t.Errorf("expected status 403, got %d", rec.Code)
	}
}

func TestViewProposalHandler_ShowsActionsThatTheUserCanTake(t *testing.T) {
	h := translationHandler(proposalRepo(openProposal()))
	view := func(userID int) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ViewProposalHandler(rec, proposalRequest("GET", nil, userID))
		return rec
	}
	changes := []string{`<del class="diff-line">Cake</del>`, `<ins class="diff-line">Pie</ins>`, "Proposed by anna", "Typo"}
	expectBody(t, view(1), append(changes, `href="/proposals/3/accept"`, `action="/proposals/3/reject"`), []string{"/withdraw"})
	expectBody(t, view(2), append(changes, `action="/proposals/3/withdraw"`), []string{"/accept\"", "/reject\""})

	rec := view(8)
	if rec.Code != http.StatusForbidden {
		t.Errorf("expected status 403, got %d", rec.Code)
	}
	expectBody(t, rec, nil, []string{"Pie"})
}

func TestViewProposalHandler_TranslatesNamesOfLanguages(t *testing.T) {
	proposal := openProposal()
	proposal.Proposed.Language = domain.German
	req := proposalRequest("GET", nil, 1)
	rec := httptest.NewRecorder()

	translationHandler(proposalRepo(proposal)).ViewProposalHandler(rec, req.WithContext(i18n.WithLanguage(req.Context(), domain.German)))

	expectBody(t, rec, []string{`<del class="diff-line">Automatisch erkennen</del>`, `<ins class="diff-line">Deutsch</ins>`, "offen"}, nil)
}

func TestAcceptProposalHandlers_SaveAdjustedProposal(t *testing.T) {
	proposal := openProposal()
	proposal.ImageChange = recipes.ImageReplaced
	repo := proposalRepo(proposal)
	var saved recipes.Recipe
	repo.UpdateRecipeFunc = func(_ context.Context, recipe recipes.Recipe) error { saved = recipe; return nil }
	h := translationHandler(repo)

	rec := httptest.NewRecorder()
	h.GetAcceptProposalHandler(rec, proposalRequest("GET", nil, 1))
	expectBody(t, rec, []string{"Accept Changes", `value="Pie"`, `src="/proposals/3/image"`, `name="use_proposed_image" value="1" checked`, `href="/proposals/3"`}, nil)

	form := url.Values{"title": {""}, "ingredients": {"- flour"}, "instructions": {"Bake"}, "version": {formVersion(t, rec)}, "note": {"Thanks"}}
	rec = httptest.NewRecorder()
	h.PostAcceptProposalHandler(rec, proposalRequest("POST", form, 1))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected status 400, got %d", rec.Code)
	}
	expectBody(t, rec, []string{"Title is required.", "Thanks", `name="use_proposed_image" value="1" >`}, nil)

	form.Set("title", "Apple Pie")
	rec = httptest.NewRecorder()
	h.PostAcceptProposalHandler(rec, proposalRequest("POST", form, 1))
	expectRedirect(t, rec, "/recipes/7")
	if saved.Title != "Apple Pie" {
		t.Errorf("unexpected recipe %+v", saved)
	}
}

func TestDecisionHandlers_LeadBackToProposal(t *testing.T) {
	open := translationHandler(proposalRepo(openProposal()))
	closedProposal := openProposal()
	closedProposal.Status = recipes.ProposalWithdrawn
	closed := translationHandler(proposalRepo(closedProposal))

	for name, tt := range map[string]struct {
		handle http.HandlerFunc
		userID int
	}{
		"reject":        {open.RejectProposalHandler, 1},
		"withdraw":      {open.WithdrawProposalHandler, 2},
		"accept closed": {closed.PostAcceptProposalHandler, 1},
		"review closed": {closed.GetAcceptProposalHandler, 1},
		"reject closed": {closed.RejectProposalHandler, 1},
	} {
		t.Run(name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			tt.handle(rec, proposalRequest("POST", nil, tt.userID))
			expectRedirect(t, rec, "/proposals/7")
		})
	}
}

func TestListProposalsHandlers_ShowProposalsForAndByUser(t *testing.T) {
	repo := &fakes.RecipeRepository{
		ListProposalsFunc: func(_ context.Context, filter recipes.ProposalFilter, _, _ int) ([]recipes.ProposalListItem, error) {
			if filter.ProposerID == 2 {
				return []recipes.ProposalListItem{{ID: 4, RecipeTitle: "Soup", Status: recipes.ProposalRejected}}, nil
			}
			return []recipes.ProposalListItem{{ID: 3, RecipeTitle: "Cake", ProposerName: "anna", Translation: domain.German, Status: recipes.ProposalOpen}}, nil
		},
	}
	h := translationHandler(repo)

	rec := httptest.NewRecorder()
	h.ListProposalsHandler(rec, proposalRequest("GET", nil, 2))
	expectBody(t, rec, []string{`href="/proposals/3"`, "Cake", "anna", "(German)", "open"}, []string{"Soup"})

	rec = httptest.NewRecorder()
	h.ListOwnProposalsHandler(rec, proposalRequest("GET", nil, 2))
	expectBody(t, rec, []string{`href="/proposals/4"`, "Soup", "rejected"}, []string{"Cake"})
}

func TestProposalImageHandler_HidesImageFromOthers(t *testing.T) {
	repo := proposalRepo(openProposal())
	repo.GetProposalImageFunc = func(context.Context, int) ([]byte, error) { return []byte("\x89PNG\r\n\x1a\nrest"), nil }
	h := translationHandler(repo)
	for userID, want := range map[int]int{1: http.StatusOK, 2: http.StatusOK, 8: http.StatusNotFound} {
		rec := httptest.NewRecorder()
		h.ProposalImageHandler(rec, proposalRequest("GET", nil, userID))
		if rec.Code != want {
			t.Errorf("user %d: expected status %d, got %d", userID, want, rec.Code)
		}
	}
}
