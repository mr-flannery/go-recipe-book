package postgres

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/adapters/imaging"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func insertProposal(t *testing.T, repo *RecipeRepository, proposal recipes.Proposal, image []byte) int {
	t.Helper()
	if proposal.Status == "" {
		proposal.Status = recipes.ProposalOpen
	}
	proposal.ImageChange = recipes.ImageKept
	id, err := repo.InsertProposal(context.Background(), proposal, image)
	if err != nil {
		t.Fatalf("failed to insert proposal: %v", err)
	}
	return id
}

func TestRecipeRepository_InsertProposal_StoresEverything(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	ctx := context.Background()
	userID := testDB.SeedUser(t, "anna", "anna@example.com", "hash", false)
	recipeID := testDB.SeedRecipe(t, "Cake", "- flour", "Mix it", testDB.SeedUser(t, "author", "author@example.com", "hash", false))
	repo := NewRecipeRepository(testDB.DB)
	imageUpdatedAt := time.Date(2026, 1, 2, 3, 4, 5, 6000, time.UTC)
	want := recipes.Proposal{
		RecipeID: recipeID, Translation: domain.German, ProposerID: userID, Status: recipes.ProposalOpen, ImageChange: recipes.ImageReplaced, Message: "Better",
		Base:      recipes.ProposalContent{Texts: recipes.Texts{Title: "Cake"}, TagNames: []string{"sweet"}, ImageUpdatedAt: &imageUpdatedAt},
		Proposed:  recipes.ProposalContent{Texts: recipes.Texts{Title: "Pie"}, PrepTime: 1, CookTime: 2, Calories: 3, Source: "Book", Language: domain.English},
		CreatedAt: imageUpdatedAt,
	}

	id, err := repo.InsertProposal(ctx, want, []byte("image"))
	if err != nil {
		t.Fatalf("failed to insert proposal: %v", err)
	}
	got, err := repo.GetProposal(ctx, id)
	if err != nil {
		t.Fatalf("failed to get proposal: %v", err)
	}
	want.ID, want.ProposerName, want.CreatedAt = id, "anna", got.CreatedAt
	if !reflect.DeepEqual(got, want) || !got.CreatedAt.Equal(imageUpdatedAt) {
		t.Errorf("expected %+v, got %+v", want, got)
	}
	if image, err := repo.GetProposalImage(ctx, id); err != nil || string(image) != "image" {
		t.Errorf("unexpected image %q, %v", image, err)
	}

	if _, err := repo.GetProposal(ctx, id+1); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
	want.Status = recipes.ProposalRejected
	withoutImage := insertProposal(t, repo, want, nil)
	if _, err := repo.GetProposalImage(ctx, withoutImage); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected ErrNotFound without an image, got %v", err)
	}
}

func TestRecipeRepository_ListProposals_FiltersAndSorts(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	ctx := context.Background()
	authorID := testDB.SeedUser(t, "author", "author@example.com", "hash", false)
	annaID := testDB.SeedUser(t, "anna", "anna@example.com", "hash", false)
	benID := testDB.SeedUser(t, "ben", "ben@example.com", "hash", false)
	cakeID := testDB.SeedRecipe(t, "Cake", "- flour", "Mix it", authorID)
	soupID := testDB.SeedRecipe(t, "Soup", "- water", "Boil it", annaID)
	orphanedID := testDB.SeedRecipe(t, "Orphan", "- rice", "Cook it", benID)
	if _, err := testDB.DB.Exec("UPDATE recipes SET author_id = NULL WHERE id = $1", orphanedID); err != nil {
		t.Fatalf("failed to orphan recipe: %v", err)
	}
	repo := NewRecipeRepository(testDB.DB)
	day := func(day int) time.Time { return time.Date(2026, 1, day, 0, 0, 0, 0, time.UTC) }

	openOld := insertProposal(t, repo, recipes.Proposal{RecipeID: cakeID, ProposerID: annaID, CreatedAt: day(1)}, nil)
	openNew := insertProposal(t, repo, recipes.Proposal{RecipeID: cakeID, ProposerID: benID, CreatedAt: day(2)}, nil)
	closed := insertProposal(t, repo, recipes.Proposal{RecipeID: cakeID, ProposerID: annaID, CreatedAt: day(3), Status: recipes.ProposalAccepted, Answer: "Thanks"}, nil)
	forSoup := insertProposal(t, repo, recipes.Proposal{RecipeID: soupID, ProposerID: benID, CreatedAt: day(4)}, nil)
	forOrphan := insertProposal(t, repo, recipes.Proposal{RecipeID: orphanedID, ProposerID: annaID, CreatedAt: day(5)}, nil)

	for name, tt := range map[string]struct {
		filter recipes.ProposalFilter
		want   []int
	}{
		"for author":           {recipes.ProposalFilter{AuthorID: authorID}, []int{openNew, openOld, closed}},
		"open for author":      {recipes.ProposalFilter{AuthorID: authorID, OnlyOpen: true}, []int{openNew, openOld}},
		"for author and admin": {recipes.ProposalFilter{AuthorID: annaID, IncludeOrphaned: true}, []int{forOrphan, forSoup}},
		"by anna":              {recipes.ProposalFilter{ProposerID: annaID}, []int{forOrphan, openOld, closed}},
		"by anna for cake":     {recipes.ProposalFilter{ProposerID: annaID, RecipeID: cakeID, OnlyOpen: true}, []int{openOld}},
	} {
		items, err := repo.ListProposals(ctx, tt.filter, 10, 0)
		if err != nil {
			t.Fatalf("%s: failed to list: %v", name, err)
		}
		var got []int
		for _, item := range items {
			got = append(got, item.ID)
		}
		count, err := repo.CountProposals(ctx, tt.filter)
		if !slices.Equal(got, tt.want) || count != len(tt.want) || err != nil {
			t.Errorf("%s: expected %v, got %v and count %d, %v", name, tt.want, got, count, err)
		}
	}

	page, err := repo.ListProposals(ctx, recipes.ProposalFilter{AuthorID: authorID}, 1, 1)
	if err != nil || len(page) != 1 || page[0].ID != openOld || page[0].RecipeTitle != "Cake" || page[0].ProposerName != "anna" {
		t.Errorf("unexpected second page %+v, %v", page, err)
	}

	involving, err := repo.GetProposalsInvolving(ctx, authorID)
	if err != nil || len(involving) != 1 || involving[0].ID != closed {
		t.Errorf("expected only the answered proposal, got %+v, %v", involving, err)
	}
}

func TestRecipeService_AcceptProposal_AppliesOnlyOneOfSeveralDecisions(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	ctx := context.Background()
	author := domain.Actor{UserID: testDB.SeedUser(t, "author", "author@example.com", "hash", false)}
	proposer := domain.Actor{UserID: testDB.SeedUser(t, "anna", "anna@example.com", "hash", false)}
	recipeID := testDB.SeedRecipe(t, "Cake", "- flour", "Mix it", author.UserID)
	service := newRecipeService(testDB.DB)
	form, err := service.GetProposalForm(ctx, proposer, recipeID, "")
	if err != nil {
		t.Fatalf("failed to get the form: %v", err)
	}
	proposalID, err := service.Propose(ctx, proposer, recipeID, "", form.Version, testDraft("Pie", "dessert"), "")
	if err != nil {
		t.Fatalf("failed to propose: %v", err)
	}
	review, err := service.GetProposalReview(ctx, author, proposalID)
	if err != nil {
		t.Fatalf("failed to review: %v", err)
	}

	var accepted, rejected atomic.Int32
	testutil.RunConcurrently(6, func(i int) {
		var err error
		count := &accepted
		if i%2 == 0 {
			_, err = service.AcceptProposal(ctx, author, proposalID, review.Version, testDraft("Pie", "dessert"), false, "")
		} else {
			count = &rejected
			err = service.RejectProposal(ctx, author, proposalID, "")
		}
		if err == nil {
			count.Add(1)
		} else if !errors.Is(err, recipes.ErrProposalClosed) && !errors.Is(err, recipes.ErrRecipeChanged) {
			t.Errorf("unexpected error %v", err)
		}
	})

	if accepted.Load()+rejected.Load() != 1 {
		t.Fatalf("expected one decision, got %d and %d", accepted.Load(), rejected.Load())
	}
	recipe, err := NewRecipeRepository(testDB.DB).GetRecipe(ctx, recipeID)
	if wantTitle := map[bool]string{true: "Pie", false: "Cake"}[accepted.Load() == 1]; err != nil || recipe.Title != wantTitle {
		t.Errorf("expected title %q, got %q, %v", wantTitle, recipe.Title, err)
	}
}

func TestRecipeService_AcceptProposal_KeepsProposalOpenWhenSavingFails(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	ctx := context.Background()
	author := domain.Actor{UserID: testDB.SeedUser(t, "author", "author@example.com", "hash", false)}
	proposerID := testDB.SeedUser(t, "anna", "anna@example.com", "hash", false)
	recipeID := testDB.SeedRecipe(t, "Cake", "- flour", "Mix it", author.UserID)
	repo := NewRecipeRepository(testDB.DB)
	proposalID := insertProposal(t, repo, recipes.Proposal{RecipeID: recipeID, ProposerID: proposerID, CreatedAt: time.Now()}, nil)
	notifier := &fakes.RecipeNotifier{}
	service := recipes.NewService(failingTagRepository{repo}, imaging.NewProcessor(), notifier, time.Now)
	review, err := service.GetProposalReview(ctx, author, proposalID)
	if err != nil {
		t.Fatalf("failed to review: %v", err)
	}

	if _, err := service.AcceptProposal(ctx, author, proposalID, review.Version, testDraft("Pie", "dessert"), false, ""); err == nil {
		t.Fatal("expected an error for a tag that does not exist")
	}

	if proposal, err := repo.GetProposal(ctx, proposalID); err != nil || !proposal.IsOpen() || len(notifier.Decided) != 0 {
		t.Errorf("expected the proposal to stay open, got %+v, %v", proposal, err)
	}
}

func TestRecipeRepository_InsertProposal_AllowsOnlyOneOpenProposal(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	ctx := context.Background()
	authorID := testDB.SeedUser(t, "author", "author@example.com", "hash", false)
	annaID := testDB.SeedUser(t, "anna", "anna@example.com", "hash", false)
	benID := testDB.SeedUser(t, "ben", "ben@example.com", "hash", false)
	cakeID := testDB.SeedRecipe(t, "Cake", "- flour", "Mix it", authorID)
	soupID := testDB.SeedRecipe(t, "Soup", "- water", "Boil it", authorID)
	repo := NewRecipeRepository(testDB.DB)
	proposal := recipes.Proposal{RecipeID: cakeID, ProposerID: annaID, Status: recipes.ProposalOpen, ImageChange: recipes.ImageKept, CreatedAt: time.Now()}

	var savedID atomic.Int64
	var saved atomic.Int32
	testutil.RunConcurrently(6, func(int) {
		id, err := repo.InsertProposal(ctx, proposal, nil)
		if err == nil {
			saved.Add(1)
			savedID.Store(int64(id))
		} else if !errors.Is(err, recipes.ErrAlreadyProposed) {
			t.Errorf("unexpected error %v", err)
		}
	})
	if saved.Load() != 1 {
		t.Fatalf("expected one proposal, got %d", saved.Load())
	}

	insertProposal(t, repo, recipes.Proposal{RecipeID: cakeID, ProposerID: benID}, nil)
	insertProposal(t, repo, recipes.Proposal{RecipeID: soupID, ProposerID: annaID}, nil)
	translated := recipes.Proposal{RecipeID: cakeID, ProposerID: annaID, Translation: domain.German, Status: recipes.ProposalOpen}
	insertProposal(t, repo, translated, nil)
	if _, err := repo.InsertProposal(ctx, translated, nil); !errors.Is(err, recipes.ErrAlreadyProposed) {
		t.Errorf("expected ErrAlreadyProposed for the translation, got %v", err)
	}

	for _, status := range []recipes.ProposalStatus{recipes.ProposalAccepted, recipes.ProposalRejected, recipes.ProposalWithdrawn} {
		now := time.Now()
		if wasOpen, err := repo.CloseOpenProposal(ctx, recipes.Proposal{ID: int(savedID.Load()), Status: status, ClosedAt: &now}); err != nil || !wasOpen {
			t.Fatalf("failed to close proposal: %v, %v", wasOpen, err)
		}
		savedID.Store(int64(insertProposal(t, repo, proposal, nil)))
	}
}
