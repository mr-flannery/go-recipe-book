package worker

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func TestProcessNextTranslation_MakesRequestedTranslationAvailable(t *testing.T) {
	testutil.SkipIfShort(t)
	worker, userID := newTestWorker(t)
	worker.llm.BaseURL = startServer(t, func(rw http.ResponseWriter, _ *http.Request) {
		answer := `{"source_language": "en", "title": "Kuchen", "ingredients_md": "- Mehl", "instructions_md": "Den Teig backen"}`
		json.NewEncoder(rw).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": answer}}}})
	})
	ctx := context.Background()
	author := domain.Actor{UserID: userID}
	draft := recipes.Draft{Title: "Cake", IngredientsMD: "- flour", InstructionsMD: "Bake the dough"}
	recipeID, err := worker.recipes.Create(ctx, author, draft)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := worker.recipes.RequestTranslation(ctx, author, recipeID, domain.German); err != nil {
		t.Fatal(err)
	}

	worker.processNextTranslation()

	view, err := worker.recipes.View(ctx, author, recipeID, domain.German)
	if err != nil || view.Recipe.Title != "Kuchen" || !view.Translation.IsCurrent() || view.Translation.Job != nil {
		t.Fatalf("expected the translation, got %+v, %v", view, err)
	}

	draft.IngredientsMD = "- 2 cups flour"
	if err := worker.recipes.Update(ctx, author, recipeID, draft); err != nil {
		t.Fatal(err)
	}
	view, err = worker.recipes.View(ctx, author, recipeID, domain.German)
	if err != nil || view.Recipe.Title != "Kuchen" || !view.Translation.IsOutdated || !view.Translation.IsInProgress() {
		t.Errorf("expected the old translation while a new one is made, got %+v, %v", view, err)
	}
}
