package templates

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/extraction"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

func renderJobStatusFragment(t *testing.T, job *extraction.Job) string {
	t.Helper()
	var buf bytes.Buffer
	data := map[string]any{"Job": job, "Feedback": nil}
	if err := Templates[domain.English].ExecuteTemplate(&buf, "job-status-fragment", data); err != nil {
		t.Fatalf("failed to render job-status-fragment: %v", err)
	}
	return buf.String()
}

func TestJobStatusFragment_ShowsRetryTimeAndLastErrorWhenWaitingForRetry(t *testing.T) {
	retryAfter := time.Now().Add(5 * time.Minute)
	errMsg := "failed to fetch transcript: video page returned status 429"
	html := renderJobStatusFragment(t, &extraction.Job{
		ID: 37, Status: "pending", RetryAfter: &retryAfter, ErrorMessage: &errMsg, UpdatedAt: time.Now(),
	})

	for _, want := range []string{"next attempt at " + retryAfter.Format("Jan 2, 2006 15:04:05"), "status 429", "Retry Now"} {
		if !strings.Contains(html, want) {
			t.Errorf("expected fragment to contain %q", want)
		}
	}
	if strings.Contains(html, "Waiting in queue") {
		t.Error("expected fragment not to claim the job is waiting in queue")
	}
}

func TestJobStatusFragment_ShowsQueuedWhenPendingWithoutRetry(t *testing.T) {
	html := renderJobStatusFragment(t, &extraction.Job{ID: 1, Status: "pending", UpdatedAt: time.Now()})

	if !strings.Contains(html, "Waiting in queue") {
		t.Error("expected fragment to say the job is waiting in queue")
	}
	if strings.Contains(html, "Retry Now") {
		t.Error("expected no retry button for a freshly queued job")
	}
}

func TestRecipeTemplates_LinkToImageEndpointWhenRecipeHasImage(t *testing.T) {
	updatedAt := time.UnixMicro(1000)
	listItem := map[string]any{"Recipe": recipes.RecipeListItem{ID: 7, Title: "Soup", ImageUpdatedAt: &updatedAt}}
	page := map[string]any{
		"Recipe":     recipes.Recipe{ID: 7, Title: "Soup", ImageUpdatedAt: &updatedAt},
		"UserInfo":   &auth.UserInfo{},
		"IsAuthor":   false,
		"IsLoggedIn": false,
		"Comments":   []string{},
		"UserTags":   nil,
		"Texts":      map[string]any{"IngredientsMD": "", "InstructionsMD": "", "Units": recipes.UnitSystems{}},
	}

	tests := []struct {
		template string
		data     any
		wantSrc  string
	}{
		{"recipe-card", listItem, `src="/recipes/7/image?v=1000&amp;size=thumb"`},
		{"recipe-list-item", listItem, `src="/recipes/7/image?v=1000&amp;size=thumb"`},
		{"view.gohtml", page, `src="/recipes/7/image?v=1000"`},
		{"update.gohtml", page, `src="/recipes/7/image?v=1000"`},
	}

	for _, tt := range tests {
		t.Run(tt.template, func(t *testing.T) {
			var out bytes.Buffer
			if err := NewRenderer(Templates).Render(context.Background(), &out, tt.template, tt.data); err != nil {
				t.Fatalf("failed to render: %v", err)
			}
			if !strings.Contains(out.String(), tt.wantSrc) {
				t.Errorf("expected output to contain %s", tt.wantSrc)
			}
			if strings.Contains(out.String(), "data:image") {
				t.Error("expected no inlined image")
			}
		})
	}
}

func TestRecipeCard_ShowsPlaceholderWhenRecipeHasNoImage(t *testing.T) {
	var out bytes.Buffer
	data := map[string]any{"Recipe": recipes.RecipeListItem{ID: 7, Title: "Soup"}}
	if err := NewRenderer(Templates).Render(context.Background(), &out, "recipe-card", data); err != nil {
		t.Fatalf("failed to render: %v", err)
	}
	if strings.Contains(out.String(), "<img") || !strings.Contains(out.String(), "No Image Available") {
		t.Errorf("expected placeholder instead of an image, got %s", out.String())
	}
}
