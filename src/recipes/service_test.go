package recipes_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/adapters/imaging"
	"github.com/mr-flannery/go-recipe-book/src/adapters/postgres"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/extraction"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

const authorID = 1

var (
	author  = domain.Actor{UserID: authorID}
	other   = domain.Actor{UserID: 2, IsAdmin: true}
	visitor = domain.Actor{}
	now     = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	errRepo = errors.New("repository failed")
)

// fakeImages generates the given thumbnail for every image.
type fakeImages struct {
	thumbnail []byte
	err       error
}

func (f fakeImages) DetectContentType(data []byte) (string, bool) {
	return "image/png", !bytes.HasPrefix(data, []byte("unsupported"))
}

func (f fakeImages) WithThumbnailGenerator(_ context.Context, use func(generate recipes.ThumbnailGenerator) error) error {
	return use(func([]byte) ([]byte, error) { return f.thumbnail, f.err })
}

func newService(repo *fakes.RecipeRepository, images fakeImages) *recipes.Service {
	return recipes.NewService(repo, images, &fakes.RecipeNotifier{}, func() time.Time { return now })
}

func storedRecipe(context.Context, int) (recipes.Recipe, error) {
	return recipes.Recipe{ID: 7, AuthorID: authorID, Title: "Cake"}, nil
}

func validDraft() recipes.Draft {
	return recipes.Draft{Title: "Cake", IngredientsMD: "- flour", InstructionsMD: "Bake"}
}

func newDatabaseService(testDB *testutil.TestDatabase) *recipes.Service {
	return recipes.NewService(postgres.NewRecipeRepository(testDB.DB), imaging.NewProcessor(), &fakes.RecipeNotifier{}, time.Now)
}

func TestCreate_StoresTrimmedTextsWithAuthorAndTimes(t *testing.T) {
	var saved recipes.Recipe
	service := newService(&fakes.RecipeRepository{
		InsertRecipeFunc: func(_ context.Context, recipe recipes.Recipe) (int, error) {
			saved = recipe
			return 7, nil
		},
	}, fakeImages{})

	id, err := service.Create(context.Background(), author, recipes.Draft{
		Title: " Cake ", Description: " Sweet ", IngredientsMD: "\n- flour ", InstructionsMD: " Bake\n", Source: " Grandma ", PrepTime: 1, CookTime: 2, Calories: 3,
	})
	if err != nil || id != 7 {
		t.Fatalf("expected recipe 7, got %d, %v", id, err)
	}
	want := recipes.Recipe{
		AuthorID: authorID, Title: "Cake", Description: "Sweet", IngredientsMD: "- flour", InstructionsMD: "Bake", Source: "Grandma",
		PrepTime: 1, CookTime: 2, Calories: 3, CreatedAt: now, UpdatedAt: now,
	}
	if fmt.Sprint(saved) != fmt.Sprint(want) {
		t.Errorf("expected %+v, got %+v", want, saved)
	}
}

func TestCreate_DoesNotSaveRecipeWhenTagCreationFails(t *testing.T) {
	service := newService(&fakes.RecipeRepository{
		GetOrCreateTagFunc: func(context.Context, string) (recipes.Tag, error) { return recipes.Tag{}, errRepo },
		InsertRecipeFunc: func(context.Context, recipes.Recipe) (int, error) {
			t.Error("recipe should not be saved")
			return 0, nil
		},
	}, fakeImages{})

	draft := validDraft()
	draft.TagNames = []string{"dessert"}
	if _, err := service.Create(context.Background(), author, draft); !errors.Is(err, errRepo) {
		t.Errorf("expected the tag error, got %v", err)
	}
}

func TestCreate_NormalizesTagNamesAndSkipsBlankOnes(t *testing.T) {
	var names []string
	service := newService(&fakes.RecipeRepository{
		GetOrCreateTagFunc: func(_ context.Context, name string) (recipes.Tag, error) {
			names = append(names, name)
			return recipes.Tag{Name: name}, nil
		},
	}, fakeImages{})

	draft := validDraft()
	draft.TagNames = []string{" DESSERT ", "", "   ", "quick"}
	if _, err := service.Create(context.Background(), author, draft); err != nil {
		t.Fatalf("failed to create recipe: %v", err)
	}
	if want := []string{"dessert", "quick"}; !slices.Equal(names, want) {
		t.Errorf("expected tags %v, got %v", want, names)
	}
}

func TestCreate_StoresThumbnailOnlyWhenItIsSmallerThanTheImage(t *testing.T) {
	tests := []struct {
		name   string
		images fakeImages
		want   []byte
	}{
		{"smaller", fakeImages{thumbnail: []byte("small")}, []byte("small")},
		{"not smaller", fakeImages{thumbnail: []byte("as long as it")}, []byte{}},
		{"generation fails", fakeImages{err: errors.New("unknown format")}, []byte{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var image, thumbnail []byte
			var updatedAt time.Time
			service := newService(&fakes.RecipeRepository{
				SetImageFunc: func(_ context.Context, _ int, i, th []byte, at time.Time) error {
					image, thumbnail, updatedAt = i, th, at
					return nil
				},
			}, tt.images)

			draft := validDraft()
			draft.Image = []byte("original data")
			if _, err := service.Create(context.Background(), author, draft); err != nil {
				t.Fatalf("failed to create recipe: %v", err)
			}
			if string(image) != "original data" || !updatedAt.Equal(now) {
				t.Errorf("expected the image to be stored with the current time, got %q, %v", image, updatedAt)
			}
			if thumbnail == nil || !bytes.Equal(thumbnail, tt.want) {
				t.Errorf("expected thumbnail %q, got %#v", tt.want, thumbnail)
			}
		})
	}
}

func TestService_RejectsRecipeWhenImageHasUnsupportedType(t *testing.T) {
	service := newService(&fakes.RecipeRepository{
		GetRecipeFunc: storedRecipe,
		InsertRecipeFunc: func(context.Context, recipes.Recipe) (int, error) {
			t.Error("recipe should not be saved")
			return 0, nil
		},
		UpdateRecipeFunc: func(context.Context, recipes.Recipe) error {
			t.Error("recipe should not be updated")
			return nil
		},
	}, fakeImages{})
	draft := validDraft()
	draft.Image = []byte("unsupported")

	if _, err := service.Create(context.Background(), author, draft); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("Create: expected ErrInvalid, got %v", err)
	}
	if err := service.Update(context.Background(), author, 7, draft); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("Update: expected ErrInvalid, got %v", err)
	}
}

func TestUpdate_KeepsImageWhenNoneIsGiven(t *testing.T) {
	var updated recipes.Recipe
	service := newService(&fakes.RecipeRepository{
		GetRecipeFunc: storedRecipe,
		UpdateRecipeFunc: func(_ context.Context, recipe recipes.Recipe) error {
			updated = recipe
			return nil
		},
		SetImageFunc: func(context.Context, int, []byte, []byte, time.Time) error {
			t.Error("image should not be touched")
			return nil
		},
	}, fakeImages{})

	draft := validDraft()
	draft.Title = "Pie"
	if err := service.Update(context.Background(), author, 7, draft); err != nil {
		t.Fatalf("failed to update recipe: %v", err)
	}
	if updated.ID != 7 || updated.Title != "Pie" || !updated.UpdatedAt.Equal(now) {
		t.Errorf("unexpected update: %+v", updated)
	}
}

func TestUpdate_RemovesImageOnlyWhenAsked(t *testing.T) {
	tests := []struct {
		name        string
		removeImage bool
		image       []byte
		want        []string
	}{
		{"nothing given", false, nil, nil},
		{"remove", true, nil, []string{"delete"}},
		{"remove and new image", true, []byte("new"), []string{"delete", "set new"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls []string
			service := newService(&fakes.RecipeRepository{
				GetRecipeFunc: storedRecipe,
				DeleteImageFunc: func(context.Context, int) error {
					calls = append(calls, "delete")
					return nil
				},
				SetImageFunc: func(_ context.Context, _ int, image, _ []byte, _ time.Time) error {
					calls = append(calls, "set "+string(image))
					return nil
				},
			}, fakeImages{})

			draft := validDraft()
			draft.RemoveImage, draft.Image = tt.removeImage, tt.image
			if err := service.Update(context.Background(), author, 7, draft); err != nil {
				t.Fatalf("failed to update recipe: %v", err)
			}
			if !slices.Equal(calls, tt.want) {
				t.Errorf("expected %v, got %v", tt.want, calls)
			}
		})
	}
}

func TestGetByAuthor_ReturnsErrorWhenTagsCannotBeLoaded(t *testing.T) {
	service := newService(&fakes.RecipeRepository{
		GetRecipesByAuthorFunc: func(context.Context, int) ([]recipes.Recipe, error) { return []recipes.Recipe{{ID: 7}}, nil },
		GetTagsFunc:            func(context.Context, ...int) (map[int][]recipes.Tag, error) { return nil, errRepo },
	}, fakeImages{})
	if _, err := service.GetByAuthor(context.Background(), authorID); !errors.Is(err, errRepo) {
		t.Errorf("expected the tags error, got %v", err)
	}
}

func TestUpdate_DoesNotUpdateRecipeWhenTagCreationFails(t *testing.T) {
	service := newService(&fakes.RecipeRepository{
		GetRecipeFunc:      storedRecipe,
		GetOrCreateTagFunc: func(context.Context, string) (recipes.Tag, error) { return recipes.Tag{}, errRepo },
		UpdateRecipeFunc: func(context.Context, recipes.Recipe) error {
			t.Error("recipe should not be updated")
			return nil
		},
	}, fakeImages{})

	draft := validDraft()
	draft.TagNames = []string{"dessert"}
	if err := service.Update(context.Background(), author, 7, draft); !errors.Is(err, errRepo) {
		t.Errorf("expected the tag error, got %v", err)
	}
}

func TestService_LetsOnlyTheAuthorChangeRecipesAndComments(t *testing.T) {
	service := newService(&fakes.RecipeRepository{
		GetRecipeFunc: storedRecipe,
		GetCommentFunc: func(context.Context, int) (recipes.Comment, error) {
			return recipes.Comment{ID: 3, AuthorID: authorID}, nil
		},
	}, fakeImages{})
	ctx := context.Background()

	useCases := map[string]func(actor domain.Actor) error{
		"GetForEditing": func(actor domain.Actor) error { _, err := service.GetForEditing(ctx, actor, 7); return err },
		"Update":        func(actor domain.Actor) error { return service.Update(ctx, actor, 7, validDraft()) },
		"Delete":        func(actor domain.Actor) error { _, err := service.Delete(ctx, actor, 7); return err },
		"AddTag":        func(actor domain.Actor) error { _, err := service.AddTag(ctx, actor, 7, "quick"); return err },
		"RemoveTag":     func(actor domain.Actor) error { return service.RemoveTag(ctx, actor, 7, 1) },
		"UpdateComment": func(actor domain.Actor) error { _, err := service.UpdateComment(ctx, actor, 3, "new"); return err },
		"DeleteComment": func(actor domain.Actor) error { return service.DeleteComment(ctx, actor, 3) },
	}
	for name, run := range useCases {
		if err := run(author); err != nil {
			t.Errorf("%s: expected the author to be allowed, got %v", name, err)
		}
		for _, actor := range []domain.Actor{other, visitor} {
			if err := run(actor); !errors.Is(err, domain.ErrForbidden) {
				t.Errorf("%s: expected ErrForbidden for %+v, got %v", name, actor, err)
			}
		}
	}
}

func TestService_RejectsVisitorsForUseCasesThatNeedAUser(t *testing.T) {
	service := newService(&fakes.RecipeRepository{}, fakeImages{})
	ctx := context.Background()

	_, createErr := service.Create(ctx, visitor, validDraft())
	_, commentErr := service.AddComment(ctx, visitor, 7, "Nice")
	for name, err := range map[string]error{"Create": createErr, "AddComment": commentErr, "AddUserTag": service.AddUserTag(ctx, visitor, 7, "quick")} {
		if !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("%s: expected ErrForbidden, got %v", name, err)
		}
	}
}

func TestService_RejectsBlankTagsAndComments(t *testing.T) {
	service := newService(&fakes.RecipeRepository{
		GetRecipeFunc: storedRecipe,
		GetCommentFunc: func(context.Context, int) (recipes.Comment, error) {
			return recipes.Comment{ID: 3, AuthorID: authorID}, nil
		},
	}, fakeImages{})
	ctx := context.Background()

	_, tagErr := service.AddTag(ctx, author, 7, "  ")
	_, emptyErr := service.AddComment(ctx, author, 7, "")
	_, blankErr := service.AddComment(ctx, author, 7, " \t\n")
	_, updateErr := service.UpdateComment(ctx, author, 3, " \t\n")
	for name, err := range map[string]error{"AddTag": tagErr, "AddUserTag": service.AddUserTag(ctx, author, 7, "  "), "empty comment": emptyErr, "blank comment": blankErr, "UpdateComment": updateErr} {
		if !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("%s: expected ErrInvalid, got %v", name, err)
		}
	}
}

func TestAddUserTag_NormalizesNameAndAllowsTaggingRecipesOfOthers(t *testing.T) {
	var gotUserID int
	var gotName string
	service := newService(&fakes.RecipeRepository{
		GetRecipeFunc: storedRecipe,
		GetOrCreateUserTagFunc: func(_ context.Context, userID, _ int, name string) (recipes.UserTag, error) {
			gotUserID, gotName = userID, name
			return recipes.UserTag{}, nil
		},
	}, fakeImages{})

	if err := service.AddUserTag(context.Background(), other, 7, "  FAVORITE "); err != nil {
		t.Fatalf("failed to add personal tag: %v", err)
	}
	if gotUserID != other.UserID || gotName != "favorite" {
		t.Errorf("expected tag favorite of user %d, got %q of user %d", other.UserID, gotName, gotUserID)
	}
}

func TestAddComment_StoresCurrentTime(t *testing.T) {
	service := newService(&fakes.RecipeRepository{
		InsertCommentFunc: func(_ context.Context, comment recipes.Comment) (recipes.Comment, error) { return comment, nil },
	}, fakeImages{})

	got, err := service.AddComment(context.Background(), author, 7, "Nice")
	want := recipes.Comment{RecipeID: 7, AuthorID: authorID, ContentMD: "Nice", CreatedAt: now, UpdatedAt: now}
	if err != nil || got != want {
		t.Errorf("expected %+v, got %+v, %v", want, got, err)
	}
}

func TestList_UsesPersonalTagsOnlyForTheirOwner(t *testing.T) {
	tests := []struct {
		name         string
		actor        domain.Actor
		userTags     []string
		wantOwnerID  int
		wantUserTags []string
	}{
		{"owner filters by personal tag", author, []string{" Favorite ", ""}, authorID, []string{"favorite"}},
		{"user without personal tag filter", author, []string{" "}, authorID, nil},
		{"visitor", visitor, []string{"favorite"}, 0, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got recipes.Filter
			service := newService(&fakes.RecipeRepository{
				ListRecipesFunc: func(_ context.Context, filter recipes.Filter) ([]recipes.RecipeListItem, error) {
					got = filter
					return nil, nil
				},
			}, fakeImages{})

			if _, err := service.List(context.Background(), tt.actor, recipes.Filter{Search: " soup ", Tags: []string{"Quick"}, UserTags: tt.userTags}); err != nil {
				t.Fatalf("failed to list recipes: %v", err)
			}
			if got.UserTagOwnerID != tt.wantOwnerID || !slices.Equal(got.UserTags, tt.wantUserTags) {
				t.Errorf("expected tags %v of user %d, got %v of user %d", tt.wantUserTags, tt.wantOwnerID, got.UserTags, got.UserTagOwnerID)
			}
			if got.Search != "soup" || !slices.Equal(got.Tags, []string{"quick"}) {
				t.Errorf("expected a normalized filter, got %+v", got)
			}
		})
	}
}

func TestList_ReturnsRecipesWithTagsEvenWhenTotalIsUnknown(t *testing.T) {
	service := newService(&fakes.RecipeRepository{
		ListRecipesFunc: func(context.Context, recipes.Filter) ([]recipes.RecipeListItem, error) {
			return []recipes.RecipeListItem{{ID: 7}}, nil
		},
		CountRecipesFunc: func(context.Context, recipes.Filter) (int, error) { return 0, errRepo },
		GetTagsFunc: func(context.Context, ...int) (map[int][]recipes.Tag, error) {
			return map[int][]recipes.Tag{7: {{Name: "quick"}}}, nil
		},
		GetUserTagsFunc: func(context.Context, int, ...int) (map[int][]recipes.UserTag, error) {
			return map[int][]recipes.UserTag{7: {{Name: "favorite"}}}, nil
		},
	}, fakeImages{})

	result, err := service.List(context.Background(), author, recipes.Filter{})
	if err != nil || len(result.Recipes) != 1 {
		t.Fatalf("expected one recipe, got %+v, %v", result, err)
	}
	if recipe := result.Recipes[0]; len(recipe.Tags) != 1 || len(recipe.UserTags) != 1 {
		t.Errorf("expected tags to be attached, got %+v", recipe)
	}
}

func TestView_DistinguishesMissingRecipeFromMissingComments(t *testing.T) {
	var lookup *domain.LookupError
	service := newService(&fakes.RecipeRepository{
		GetRecipeFunc: func(context.Context, int) (recipes.Recipe, error) { return recipes.Recipe{}, domain.ErrNotFound },
	}, fakeImages{})
	if _, err := service.View(context.Background(), visitor, 7, domain.English); !errors.Is(err, domain.ErrNotFound) || !errors.As(err, &lookup) {
		t.Errorf("expected a failed lookup, got %v", err)
	}

	service = newService(&fakes.RecipeRepository{
		GetRecipeFunc:   storedRecipe,
		GetCommentsFunc: func(context.Context, int) ([]recipes.Comment, error) { return nil, errRepo },
	}, fakeImages{})
	if _, err := service.View(context.Background(), visitor, 7, domain.English); !errors.Is(err, errRepo) || errors.As(err, &lookup) {
		t.Errorf("expected the comments error, got %v", err)
	}
}

func TestGetThumbnail_ReturnsOriginalWhenThumbnailIsEmpty(t *testing.T) {
	service := newService(&fakes.RecipeRepository{
		GetThumbnailFunc: func(context.Context, int) (recipes.Thumbnail, error) {
			return recipes.Thumbnail{IsGenerated: true}, nil
		},
		GetImageFunc: func(context.Context, int) (recipes.RecipeImage, error) {
			return recipes.RecipeImage{Data: []byte("original")}, nil
		},
	}, fakeImages{})

	image, err := service.GetThumbnail(context.Background(), 7)
	if err != nil || string(image.Data) != "original" || image.ContentType != "image/png" {
		t.Errorf("expected the original, got %+v, %v", image, err)
	}
}

func TestGetThumbnail_StoresMissingThumbnailForTheLoadedVersion(t *testing.T) {
	var stored []byte
	var version time.Time
	service := newService(&fakes.RecipeRepository{
		GetThumbnailFunc: func(context.Context, int) (recipes.Thumbnail, error) { return recipes.Thumbnail{}, nil },
		GetImageFunc: func(context.Context, int) (recipes.RecipeImage, error) {
			return recipes.RecipeImage{Data: []byte("original"), UpdatedAt: now}, nil
		},
		SetMissingThumbnailFunc: func(_ context.Context, _ int, thumbnail []byte, imageUpdatedAt time.Time) error {
			stored, version = thumbnail, imageUpdatedAt
			return errRepo
		},
	}, fakeImages{thumbnail: []byte("small")})

	image, err := service.GetThumbnail(context.Background(), 7)
	if err != nil || string(image.Data) != "small" {
		t.Errorf("expected the thumbnail even if storing it fails, got %+v, %v", image, err)
	}
	if string(stored) != "small" || !version.Equal(now) {
		t.Errorf("expected the thumbnail to be stored for version %v, got %q for %v", now, stored, version)
	}
}

func TestGetImage_ReturnsErrNotFoundWhenTypeIsUnsupported(t *testing.T) {
	service := newService(&fakes.RecipeRepository{
		GetImageFunc: func(context.Context, int) (recipes.RecipeImage, error) {
			return recipes.RecipeImage{Data: []byte("unsupported")}, nil
		},
	}, fakeImages{})
	if _, err := service.GetImage(context.Background(), 7); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}

func TestCreate_KeepsAllTagsWhenRecipesShareNewTags(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	service := newDatabaseService(testDB)
	actor := domain.Actor{UserID: testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)}

	for round := range 5 {
		names := []string{fmt.Sprintf("a-%d", round), fmt.Sprintf("b-%d", round), fmt.Sprintf("c-%d", round)}
		reversed := slices.Clone(names)
		slices.Reverse(reversed)

		testutil.RunConcurrently(8, func(i int) {
			// Different orders would deadlock if tags were created while holding locks on other tags.
			draft := validDraft()
			draft.TagNames = names
			if i%2 == 1 {
				draft.TagNames = reversed
			}
			recipeID, err := service.Create(context.Background(), actor, draft)
			if err != nil {
				t.Errorf("failed to create recipe: %v", err)
				return
			}
			recipe, err := service.GetForEditing(context.Background(), actor, recipeID)
			if err != nil {
				t.Errorf("failed to get recipe: %v", err)
			}
			if len(recipe.Tags) != len(names) {
				t.Errorf("expected %d tags, got %v", len(names), recipe.Tags)
			}
		})
	}
}

func TestCreateFromExtraction_SavesWithoutTagsWhenTagCreationFails(t *testing.T) {
	service := newService(&fakes.RecipeRepository{
		GetOrCreateTagFunc: func(context.Context, string) (recipes.Tag, error) { return recipes.Tag{}, errRepo },
		InsertRecipeFunc:   func(context.Context, recipes.Recipe) (int, error) { return 123, nil },
		AssignTagFunc: func(context.Context, int, int) error {
			t.Error("expected no tags")
			return nil
		},
	}, fakeImages{})

	recipe, err := service.CreateFromExtraction(context.Background(), 1, authorID, recipes.Draft{Title: "Cake", TagNames: []string{"dessert"}})
	if err != nil {
		t.Fatalf("expected the recipe to be saved, got: %v", err)
	}
	if recipe.ID != 123 {
		t.Errorf("expected recipe ID 123, got %d", recipe.ID)
	}
}

func TestCreateFromExtraction_DropsNumbersWhenTheyAreNegative(t *testing.T) {
	service := newService(&fakes.RecipeRepository{}, fakeImages{})
	draft := recipes.Draft{Title: "Cake", PrepTime: -1, CookTime: 25, Calories: -300}

	recipe, err := service.CreateFromExtraction(context.Background(), 1, authorID, draft)

	if err != nil {
		t.Fatalf("expected the recipe to be saved, got: %v", err)
	}
	if recipe.PrepTime != 0 || recipe.CookTime != 25 || recipe.Calories != 0 {
		t.Errorf("expected only the cook time to be kept, got %+v", recipe)
	}
}

func TestCreateFromExtraction_RequiresOnlyATitle(t *testing.T) {
	service := newService(&fakes.RecipeRepository{}, fakeImages{})
	if _, err := service.CreateFromExtraction(context.Background(), 1, authorID, recipes.Draft{Title: "Cake"}); err != nil {
		t.Errorf("expected a title to be enough, got %v", err)
	}
	if _, err := service.CreateFromExtraction(context.Background(), 1, authorID, recipes.Draft{IngredientsMD: "- flour"}); !errors.Is(err, domain.ErrInvalid) {
		t.Errorf("expected ErrInvalid without a title, got %v", err)
	}
}

func TestCreateFromExtraction_ReturnsSameRecipeWhenSavedConcurrentlyForSameJob(t *testing.T) {
	testDB := testutil.GetTestDatabase(t)
	service := newDatabaseService(testDB)
	userID := testDB.SeedUser(t, "testuser", "test@example.com", "hash", false)
	jobID, err := extraction.NewService(postgres.NewExtractionRepository(testDB.DB), time.Now).SubmitWebsite(context.Background(), domain.Actor{UserID: userID}, "https://example.com")
	if err != nil {
		t.Fatalf("failed to create job: %v", err)
	}

	ids := make([]int, 8)
	testutil.RunConcurrently(len(ids), func(i int) {
		recipe, err := service.CreateFromExtraction(context.Background(), jobID, userID, recipes.Draft{Title: "Cake", TagNames: []string{"dessert"}})
		if err != nil {
			t.Errorf("failed to create recipe: %v", err)
		}
		ids[i] = recipe.ID
	})

	if len(slices.Compact(ids)) != 1 {
		t.Errorf("expected the same recipe for all callers, got %v", ids)
	}
	all, err := service.GetByAuthor(context.Background(), userID)
	if err != nil {
		t.Fatalf("failed to get recipes: %v", err)
	}
	if len(all) != 1 {
		t.Errorf("expected 1 recipe, got %d", len(all))
	}
}
