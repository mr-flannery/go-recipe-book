package recipes_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

var proposer = domain.Actor{UserID: 5}

// proposalStore keeps one recipe with its tags and translation, and one proposal.
type proposalStore struct {
	*fakes.RecipeRepository
	recipe       recipes.Recipe
	tags         []recipes.Tag
	translations []recipes.Translation
	proposal     recipes.Proposal
	image        []byte
	savedImage   []byte
	notifier     *fakes.RecipeNotifier
	service      *recipes.Service
}

func newProposalStore() *proposalStore {
	store := &proposalStore{
		recipe: recipes.Recipe{
			ID: 7, AuthorID: authorID, Title: "Cake", IngredientsMD: "- flour\r\n- sugar", InstructionsMD: "Mix\r\nBake", PrepTime: 10, Language: domain.English,
		},
		tags:     []recipes.Tag{{ID: 1, Name: "sweet"}},
		notifier: &fakes.RecipeNotifier{},
	}
	store.RecipeRepository = &fakes.RecipeRepository{
		GetRecipeFunc: func(context.Context, int) (recipes.Recipe, error) { return store.recipe, nil },
		GetTagsFunc: func(context.Context, ...int) (map[int][]recipes.Tag, error) {
			return map[int][]recipes.Tag{7: store.tags}, nil
		},
		GetOrCreateTagFunc:  func(_ context.Context, name string) (recipes.Tag, error) { return recipes.Tag{Name: name}, nil },
		UnassignAllTagsFunc: func(context.Context, int) error { store.tags = nil; return nil },
		AssignTagFunc:       func(context.Context, int, int) error { return nil },
		UpdateRecipeFunc:    func(_ context.Context, recipe recipes.Recipe) error { store.recipe = recipe; return nil },
		SetImageFunc: func(_ context.Context, _ int, image, _ []byte, _ time.Time) error {
			store.savedImage = image
			return nil
		},
		GetTranslationsFunc: func(context.Context, int) ([]recipes.Translation, error) { return store.translations, nil },
		SaveTranslationFunc: func(_ context.Context, translation recipes.Translation) error {
			store.translations = []recipes.Translation{translation}
			return nil
		},
		InsertProposalFunc: func(_ context.Context, proposal recipes.Proposal, image []byte) (int, error) {
			store.proposal, store.image = proposal, image
			store.proposal.ID = 3
			return 3, nil
		},
		GetProposalFunc:      func(context.Context, int) (recipes.Proposal, error) { return store.proposal, nil },
		GetProposalImageFunc: func(context.Context, int) ([]byte, error) { return store.image, nil },
		CloseOpenProposalFunc: func(_ context.Context, proposal recipes.Proposal) (bool, error) {
			wasOpen := store.proposal.IsOpen()
			if wasOpen {
				store.proposal = proposal
			}
			return wasOpen, nil
		},
	}
	store.service = recipes.NewService(store, fakeImages{}, store.notifier, func() time.Time { return now })
	return store
}

// draft returns what the form contains if nothing is changed.
func (s *proposalStore) draft() recipes.Draft {
	return recipes.Draft{
		Title: s.recipe.Title, IngredientsMD: s.recipe.IngredientsMD, InstructionsMD: s.recipe.InstructionsMD,
		PrepTime: s.recipe.PrepTime, Language: s.recipe.Language, TagNames: recipes.TagNames(s.tags),
	}
}

func (s *proposalStore) version(t *testing.T, translation domain.Language) string {
	t.Helper()
	form, err := s.service.GetProposalForm(context.Background(), proposer, 7, translation)
	if err != nil {
		t.Fatalf("failed to get the form: %v", err)
	}
	return form.Version
}

func (s *proposalStore) propose(t *testing.T, change func(draft *recipes.Draft)) {
	t.Helper()
	draft := s.draft()
	change(&draft)
	if _, err := s.service.Propose(context.Background(), proposer, 7, "", s.version(t, ""), draft, " Better "); err != nil {
		t.Fatalf("failed to propose: %v", err)
	}
}

func (s *proposalStore) review(t *testing.T) recipes.ProposalReview {
	t.Helper()
	review, err := s.service.GetProposalReview(context.Background(), author, 3)
	if err != nil {
		t.Fatalf("failed to get the review: %v", err)
	}
	return review
}

func draftOf(recipe recipes.Recipe) recipes.Draft {
	return recipes.Draft{
		Title: recipe.Title, Description: recipe.Description, IngredientsMD: recipe.IngredientsMD, InstructionsMD: recipe.InstructionsMD,
		PrepTime: recipe.PrepTime, CookTime: recipe.CookTime, Calories: recipe.Calories, Source: recipe.Source, Language: recipe.Language,
		TagNames: recipes.TagNames(recipe.Tags),
	}
}

func TestPropose_SavesProposalAndTellsAuthor(t *testing.T) {
	store := newProposalStore()

	store.propose(t, func(draft *recipes.Draft) { draft.Title = "Pie"; draft.Image = []byte("image") })

	p := store.proposal
	if p.RecipeID != 7 || p.ProposerID != proposer.UserID || !p.IsOpen() || p.Message != "Better" || !p.CreatedAt.Equal(now) {
		t.Errorf("unexpected proposal %+v", p)
	}
	if p.Base.Title != "Cake" || p.Proposed.Title != "Pie" || !p.ReplacesImage() || string(store.image) != "image" {
		t.Errorf("unexpected contents %+v", p)
	}
	if len(store.notifier.Received) != 1 || store.notifier.Received[0].ID != 3 {
		t.Errorf("expected the author to be told, got %+v", store.notifier.Received)
	}
}

func TestPropose_SucceedsWhenAuthorCanNotBeTold(t *testing.T) {
	store := newProposalStore()
	store.notifier.Err = errRepo

	store.propose(t, func(draft *recipes.Draft) { draft.Title = "Pie" })
}

func TestPropose_RejectsUsersWhoCanNotPropose(t *testing.T) {
	store := newProposalStore()
	draft := validDraft()
	for name, actor := range map[string]domain.Actor{"visitor": visitor, "author": author} {
		if _, err := store.service.Propose(context.Background(), actor, 7, "", "", draft, ""); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("%s: expected ErrForbidden, got %v", name, err)
		}
	}
}

func TestPropose_RejectsUnusableProposals(t *testing.T) {
	store := newProposalStore()
	version := store.version(t, "")
	propose := func(version string, change func(draft *recipes.Draft)) error {
		draft := store.draft()
		change(&draft)
		_, err := store.service.Propose(context.Background(), proposer, 7, "", version, draft, "")
		return err
	}
	for name, change := range map[string]func(*recipes.Draft){
		"nothing changed":     func(*recipes.Draft) {},
		"only line endings":   func(d *recipes.Draft) { d.IngredientsMD = "- flour\n- sugar\n" },
		"only tag case":       func(d *recipes.Draft) { d.TagNames = []string{" Sweet "} },
		"no image to remove":  func(d *recipes.Draft) { d.RemoveImage = true },
		"no title":            func(d *recipes.Draft) { d.Title = " " },
		"unsupported picture": func(d *recipes.Draft) { d.Image = []byte("unsupported") },
	} {
		if err := propose(version, change); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: expected ErrInvalid, got %v", name, err)
		}
	}

	rename := func(d *recipes.Draft) { d.Title = "Pie" }
	store.recipe.PrepTime = 15
	if err := propose(version, rename); !errors.Is(err, recipes.ErrRecipeChanged) {
		t.Errorf("expected ErrRecipeChanged, got %v", err)
	}
	if err := propose(store.version(t, ""), rename); err != nil {
		t.Errorf("expected no error with the current version, got %v", err)
	}
}

func TestGetProposalReview_KeepsLaterChangesOfAuthor(t *testing.T) {
	store := newProposalStore()
	store.propose(t, func(draft *recipes.Draft) {
		draft.IngredientsMD = "- flour\n- honey"
		draft.PrepTime = 20
		draft.TagNames = []string{"easy"}
	})
	store.recipe.InstructionsMD = "Mix\nBake for an hour"
	store.recipe.PrepTime = 15
	store.tags = []recipes.Tag{{Name: "sweet"}, {Name: "vegan"}}

	review := store.review(t)

	got := review.Merged
	if got.IngredientsMD != "- flour\n- honey" || got.InstructionsMD != "Mix\nBake for an hour" || got.PrepTime != 20 {
		t.Errorf("unexpected recipe %+v", got)
	}
	if tags := recipes.TagNames(got.Tags); !slices.Equal(tags, []string{"easy", "vegan"}) {
		t.Errorf("unexpected tags %v", tags)
	}
	if !slices.Equal(review.Conflicts, []recipes.ProposalField{recipes.PrepTimeField}) {
		t.Errorf("unexpected conflicts %v", review.Conflicts)
	}
}

func TestViewProposal_ShowsWhatAcceptingWouldChange(t *testing.T) {
	store := newProposalStore()
	store.propose(t, func(draft *recipes.Draft) { draft.IngredientsMD = "- flour\n- honey"; draft.Title = "Pie" })
	store.recipe.IngredientsMD = "- salt\n- flour\n- sugar"
	store.recipe.Title = "Pie"

	view, err := store.service.ViewProposal(context.Background(), author, 3)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	want := []recipes.DiffLine{{Text: "- salt", IsRemoved: true}, {Text: "- flour"}, {Text: "- sugar", IsRemoved: true}, {Text: "- honey", IsAdded: true}}
	if len(view.Changes) != 1 || view.Changes[0].Field != recipes.IngredientsField || !slices.Equal(view.Changes[0].Lines, want) {
		t.Errorf("unexpected changes %+v", view.Changes)
	}
	if !slices.Equal(view.Conflicts, []recipes.ProposalField{recipes.IngredientsField}) {
		t.Errorf("unexpected conflicts %v", view.Conflicts)
	}

	store.proposal.Status = recipes.ProposalRejected
	view, err = store.service.ViewProposal(context.Background(), author, 3)
	if err != nil || len(view.Changes) != 2 || len(view.Conflicts) != 0 || view.CanReview {
		t.Errorf("expected a closed proposal to show what was proposed, got %+v, %v", view, err)
	}
}

func TestViewProposal_IsLimitedToAuthorAndProposer(t *testing.T) {
	store := newProposalStore()
	store.propose(t, func(draft *recipes.Draft) { draft.Title = "Pie"; draft.Image = []byte("image") })
	admin := domain.Actor{UserID: 9, IsAdmin: true}

	for name, tt := range map[string]struct {
		actor                  domain.Actor
		canReview, canWithdraw bool
	}{
		"author":   {actor: author, canReview: true},
		"proposer": {actor: proposer, canWithdraw: true},
	} {
		view, err := store.service.ViewProposal(context.Background(), tt.actor, 3)
		if err != nil || view.CanReview != tt.canReview || view.CanWithdraw != tt.canWithdraw {
			t.Errorf("%s: unexpected view %+v, %v", name, view, err)
		}
	}
	for name, actor := range map[string]domain.Actor{"visitor": visitor, "another user": {UserID: 8}, "admin": admin} {
		if _, err := store.service.ViewProposal(context.Background(), actor, 3); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("%s: expected ErrForbidden, got %v", name, err)
		}
		if _, err := store.service.GetProposalImage(context.Background(), actor, 3); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("%s: expected ErrForbidden for the image, got %v", name, err)
		}
	}

	store.recipe.AuthorID = 0
	if view, err := store.service.ViewProposal(context.Background(), admin, 3); err != nil || !view.CanReview {
		t.Errorf("expected admins to review proposals for orphaned recipes, got %+v, %v", view, err)
	}
}

func TestAcceptProposal_SavesAdjustedVersionAndTellsProposer(t *testing.T) {
	store := newProposalStore()
	store.propose(t, func(draft *recipes.Draft) { draft.Title = "Pie"; draft.Image = []byte("image") })
	review := store.review(t)
	draft := draftOf(review.Merged)
	draft.Description = "Adjusted"

	if _, err := store.service.AcceptProposal(context.Background(), author, 3, review.Version, draft, true, " Thanks "); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if store.recipe.Title != "Pie" || store.recipe.Description != "Adjusted" || store.recipe.AuthorID != authorID || string(store.savedImage) != "image" {
		t.Errorf("unexpected recipe %+v with image %q", store.recipe, store.savedImage)
	}
	p := store.proposal
	if p.Status != recipes.ProposalAccepted || p.Answer != "Thanks" || p.ClosedAt == nil || !p.ClosedAt.Equal(now) {
		t.Errorf("unexpected proposal %+v", p)
	}
	if len(store.notifier.Decided) != 1 {
		t.Errorf("expected the proposer to be told once, got %+v", store.notifier.Decided)
	}

	if _, err := store.service.AcceptProposal(context.Background(), author, 3, review.Version, draft, true, ""); !errors.Is(err, recipes.ErrProposalClosed) {
		t.Errorf("expected ErrProposalClosed, got %v", err)
	}
}

func TestAcceptProposal_PrefersImageOfAuthor(t *testing.T) {
	for name, tt := range map[string]struct {
		image       []byte
		useProposed bool
		want        string
	}{
		"image of the author": {image: []byte("mine"), useProposed: true, want: "mine"},
		"without image":       {},
	} {
		store := newProposalStore()
		store.propose(t, func(draft *recipes.Draft) { draft.Image = []byte("image") })
		review := store.review(t)
		draft := draftOf(review.Merged)
		draft.Image = tt.image

		if _, err := store.service.AcceptProposal(context.Background(), author, 3, review.Version, draft, tt.useProposed, ""); err != nil {
			t.Fatalf("%s: expected no error, got %v", name, err)
		}
		if string(store.savedImage) != tt.want {
			t.Errorf("%s: expected image %q, got %q", name, tt.want, store.savedImage)
		}
	}
}

func TestAcceptProposal_ChangesNothingWhenItIsNotPossible(t *testing.T) {
	store := newProposalStore()
	store.propose(t, func(draft *recipes.Draft) { draft.Title = "Pie" })
	review := store.review(t)
	draft := draftOf(review.Merged)
	accept := func(actor domain.Actor, version string, draft recipes.Draft) error {
		_, err := store.service.AcceptProposal(context.Background(), actor, 3, version, draft, false, "")
		return err
	}

	if err := accept(proposer, review.Version, draft); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("expected proposers not to accept their own proposals, got %v", err)
	}
	if err := accept(author, review.Version, recipes.Draft{}); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("expected ErrInvalid, got %v", err)
	}
	store.recipe.PrepTime = 15
	if err := accept(author, review.Version, draft); !errors.Is(err, recipes.ErrRecipeChanged) {
		t.Errorf("expected ErrRecipeChanged, got %v", err)
	}
	if store.recipe.Title != "Cake" || !store.proposal.IsOpen() || len(store.notifier.Decided) != 0 {
		t.Errorf("expected no change, got %+v and %+v", store.recipe, store.proposal)
	}
}

func TestProposalsForTranslations_ChangeOnlyTheTranslation(t *testing.T) {
	store := newProposalStore()
	ctx := context.Background()
	if _, err := store.service.GetProposalForm(ctx, proposer, 7, domain.German); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected ErrNotFound without a translation, got %v", err)
	}
	store.translations = []recipes.Translation{{RecipeID: 7, Language: domain.German, Texts: recipes.Texts{Title: "Kuhcen", IngredientsMD: "- Mehl", InstructionsMD: "Backen"}}}

	draft := recipes.Draft{Title: "Kuchen", IngredientsMD: "- Mehl", InstructionsMD: "Backen", PrepTime: 99, Image: []byte("image")}
	if _, err := store.service.Propose(ctx, proposer, 7, domain.German, store.version(t, domain.German), draft, ""); err != nil {
		t.Fatalf("failed to propose: %v", err)
	}
	if store.proposal.Translation != domain.German || store.proposal.Proposed.PrepTime != 0 || store.image != nil {
		t.Errorf("expected only texts, got %+v", store.proposal)
	}
	review := store.review(t)
	if review.Merged.Title != "Kuchen" || review.Merged.PrepTime != 10 {
		t.Errorf("unexpected recipe %+v", review.Merged)
	}
	if _, err := store.service.AcceptProposal(ctx, author, 3, review.Version, draft, true, ""); err != nil {
		t.Fatalf("failed to accept: %v", err)
	}
	if got := store.translations[0]; got.Title != "Kuchen" || !got.IsEdited {
		t.Errorf("unexpected translation %+v", got)
	}
	if store.recipe.Title != "Cake" || store.recipe.PrepTime != 10 {
		t.Errorf("expected the original to stay, got %+v", store.recipe)
	}
}

func TestProposalsForTranslations_CanOnlyBeRejectedWhenTranslationWasDeleted(t *testing.T) {
	store := newProposalStore()
	store.proposal = recipes.Proposal{ID: 3, RecipeID: 7, ProposerID: 5, Translation: domain.German, Status: recipes.ProposalOpen}

	view, err := store.service.ViewProposal(context.Background(), author, 3)
	if err != nil || !view.IsObsolete || view.CanAccept() || !view.CanReview {
		t.Errorf("unexpected view %+v, %v", view, err)
	}
	if _, err := store.service.GetProposalReview(context.Background(), author, 3); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("expected ErrInvalid, got %v", err)
	}
	if err := store.service.RejectProposal(context.Background(), author, 3, ""); err != nil {
		t.Errorf("expected no error, got %v", err)
	}
}

func TestRejectAndWithdrawProposal_AreLimitedToTheRightUser(t *testing.T) {
	ctx := context.Background()
	store := newProposalStore()
	store.propose(t, func(draft *recipes.Draft) { draft.Title = "Pie" })

	if err := store.service.RejectProposal(ctx, proposer, 3, ""); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("expected ErrForbidden, got %v", err)
	}
	if err := store.service.WithdrawProposal(ctx, author, 3); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("expected ErrForbidden, got %v", err)
	}
	if err := store.service.WithdrawProposal(ctx, proposer, 3); err != nil || store.proposal.Status != recipes.ProposalWithdrawn {
		t.Errorf("expected the proposal to be withdrawn, got %+v, %v", store.proposal, err)
	}
	if err := store.service.RejectProposal(ctx, author, 3, ""); !errors.Is(err, recipes.ErrProposalClosed) {
		t.Errorf("expected ErrProposalClosed, got %v", err)
	}
	if len(store.notifier.Decided) != 0 {
		t.Errorf("expected nobody to be told, got %+v", store.notifier.Decided)
	}

	store.proposal.Status = recipes.ProposalOpen
	if err := store.service.RejectProposal(ctx, author, 3, "No"); err != nil || store.proposal.Answer != "No" || len(store.notifier.Decided) != 1 {
		t.Errorf("expected the proposal to be rejected, got %+v, %v", store.proposal, err)
	}
}

func TestCountProposalsToReview_IncludesOrphanedRecipesOnlyForAdmins(t *testing.T) {
	var filter recipes.ProposalFilter
	service := newService(&fakes.RecipeRepository{
		CountProposalsFunc: func(_ context.Context, f recipes.ProposalFilter) (int, error) { filter = f; return 2, nil },
	}, fakeImages{})

	for _, actor := range []domain.Actor{author, {UserID: 9, IsAdmin: true}} {
		count, err := service.CountProposalsToReview(context.Background(), actor)
		want := recipes.ProposalFilter{AuthorID: actor.UserID, IncludeOrphaned: actor.IsAdmin, OnlyOpen: true}
		if err != nil || count != 2 || filter != want {
			t.Errorf("expected %+v, got %+v, %d, %v", want, filter, count, err)
		}
	}
	if count, err := service.CountProposalsToReview(context.Background(), visitor); err != nil || count != 0 {
		t.Errorf("expected visitors to have none, got %d, %v", count, err)
	}
}

func TestView_ShowsOtherUsersOnlyTheirOwnProposals(t *testing.T) {
	var filters []recipes.ProposalFilter
	service := newService(&fakes.RecipeRepository{
		GetRecipeFunc: storedRecipe,
		ListProposalsFunc: func(_ context.Context, filter recipes.ProposalFilter, _, _ int) ([]recipes.ProposalListItem, error) {
			filters = append(filters, filter)
			return nil, nil
		},
	}, fakeImages{})
	for _, actor := range []domain.Actor{author, proposer, visitor} {
		if _, err := service.View(context.Background(), actor, 7, domain.English); err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
	}
	want := []recipes.ProposalFilter{{RecipeID: 7, OnlyOpen: true}, {RecipeID: 7, ProposerID: proposer.UserID, OnlyOpen: true}}
	if !slices.Equal(filters, want) {
		t.Errorf("expected %+v, got %+v", want, filters)
	}
}

func TestOpenProposals_AreLinkedForTheSameUserAndLanguageOnly(t *testing.T) {
	const forOriginal, forTranslation = 3, 4
	store := newProposalStore()
	store.translations = []recipes.Translation{{RecipeID: 7, Language: domain.German, Texts: recipes.Texts{Title: "Kuchen"}}}
	var open []recipes.ProposalListItem
	store.ListProposalsFunc = func(context.Context, recipes.ProposalFilter, int, int) ([]recipes.ProposalListItem, error) {
		return open, nil
	}
	ofOriginal := recipes.ProposalListItem{ID: forOriginal, ProposerID: proposer.UserID}
	ofTranslation := recipes.ProposalListItem{ID: forTranslation, ProposerID: proposer.UserID, Translation: domain.German}
	ofOther := recipes.ProposalListItem{ID: 9, ProposerID: 99}

	for name, tt := range map[string]struct {
		open                          []recipes.ProposalListItem
		wantOriginal, wantTranslation int
	}{
		"none":            {nil, 0, 0},
		"for original":    {[]recipes.ProposalListItem{ofOriginal}, forOriginal, 0},
		"for translation": {[]recipes.ProposalListItem{ofTranslation}, 0, forTranslation},
		"for both":        {[]recipes.ProposalListItem{ofTranslation, ofOriginal}, forOriginal, forTranslation},
		"of another user": {[]recipes.ProposalListItem{ofOther}, 0, 0},
	} {
		open = tt.open
		for shown, want := range map[domain.Language]int{domain.English: tt.wantOriginal, domain.German: tt.wantTranslation} {
			view, err := store.service.View(context.Background(), proposer, 7, shown)
			if err != nil || view.OwnProposalID != want {
				t.Errorf("%s: expected proposal %d on the page in %s, got %d, %v", name, want, shown, view.OwnProposalID, err)
			}
			translation := shown
			if shown == domain.English {
				translation = ""
			}
			form, err := store.service.GetProposalForm(context.Background(), proposer, 7, translation)
			if err != nil || form.OpenProposalID != want {
				t.Errorf("%s: expected proposal %d for the form in %s, got %d, %v", name, want, shown, form.OpenProposalID, err)
			}
		}
	}
}
