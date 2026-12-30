package worker

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func recordSpans(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	recorder := tracetest.NewSpanRecorder()
	original := translationTracer
	translationTracer = sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)).Tracer("test")
	t.Cleanup(func() { translationTracer = original })
	return recorder
}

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

	spans := recordSpans(t)
	worker.processNextTranslation()
	worker.processNextTranslation()

	attributes := map[attribute.Key]string{}
	jobSpans := 0
	for _, span := range spans.Ended() {
		if span.Name() == "translation.process_job" {
			jobSpans++
			for _, a := range span.Attributes() {
				attributes[a.Key] = a.Value.Emit()
			}
		}
	}
	if jobSpans != 1 || attributes["translation.language"] != "de" || attributes["job.status"] != "completed" || attributes["job.attempt"] != "1" {
		t.Errorf("expected one span for the job, got %d with %v", jobSpans, attributes)
	}

	view, err := worker.recipes.View(ctx, author, recipeID, domain.German)
	if err != nil || view.Recipe.Title != "Kuchen" || !view.Translation.IsCurrent() || view.Translation.Job.Status != recipes.TranslationJobCompleted {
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
