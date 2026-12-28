package templates

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/models"
	"github.com/mr-flannery/go-recipe-book/src/store"
)

func TestIsStuckProcessing(t *testing.T) {
	fn := funcMap["isStuckProcessing"].(func(string, time.Time) bool)

	now := time.Now()

	tests := []struct {
		name      string
		status    string
		updatedAt time.Time
		want      bool
	}{
		{
			name:      "processing for 6 minutes is stuck",
			status:    "processing",
			updatedAt: now.Add(-6 * time.Minute),
			want:      true,
		},
		{
			name:      "processing for 4 minutes is not stuck",
			status:    "processing",
			updatedAt: now.Add(-4 * time.Minute),
			want:      false,
		},
		{
			name:      "failed status is never stuck-processing",
			status:    "failed",
			updatedAt: now.Add(-1 * time.Hour),
			want:      false,
		},
		{
			name:      "pending status is never stuck-processing",
			status:    "pending",
			updatedAt: now.Add(-1 * time.Hour),
			want:      false,
		},
		{
			name:      "completed status is never stuck-processing",
			status:    "completed",
			updatedAt: now.Add(-1 * time.Hour),
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := fn(tt.status, tt.updatedAt)
			if got != tt.want {
				t.Errorf("isStuckProcessing(%q, %v) = %v, want %v", tt.status, tt.updatedAt, got, tt.want)
			}
		})
	}
}

func renderJobStatusFragment(t *testing.T, job *store.ExtractionJob) string {
	t.Helper()
	var buf bytes.Buffer
	data := map[string]any{"Job": job, "Feedback": nil}
	if err := Templates.ExecuteTemplate(&buf, "job-status-fragment", data); err != nil {
		t.Fatalf("failed to render job-status-fragment: %v", err)
	}
	return buf.String()
}

func TestJobStatusFragment_ShowsRetryTimeAndLastErrorWhenWaitingForRetry(t *testing.T) {
	retryAfter := time.Now().Add(5 * time.Minute)
	errMsg := "failed to fetch transcript: video page returned status 429"
	html := renderJobStatusFragment(t, &store.ExtractionJob{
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
	html := renderJobStatusFragment(t, &store.ExtractionJob{ID: 1, Status: "pending", UpdatedAt: time.Now()})

	if !strings.Contains(html, "Waiting in queue") {
		t.Error("expected fragment to say the job is waiting in queue")
	}
	if strings.Contains(html, "Retry Now") {
		t.Error("expected no retry button for a freshly queued job")
	}
}

func TestRecipeTemplates_LinkToImageEndpointWhenRecipeHasImage(t *testing.T) {
	updatedAt := time.UnixMicro(1000)
	listItem := map[string]any{"Recipe": models.RecipeListItem{ID: 7, Title: "Soup", ImageUpdatedAt: &updatedAt}}
	page := map[string]any{
		"Recipe":     models.Recipe{ID: 7, Title: "Soup", ImageUpdatedAt: &updatedAt},
		"UserInfo":   &auth.UserInfo{},
		"IsAuthor":   false,
		"IsLoggedIn": false,
		"Comments":   []string{},
		"UserTags":   nil,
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
			if err := NewRenderer(Templates).Render(&out, tt.template, tt.data); err != nil {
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
	data := map[string]any{"Recipe": models.RecipeListItem{ID: 7, Title: "Soup"}}
	if err := NewRenderer(Templates).Render(&out, "recipe-card", data); err != nil {
		t.Fatalf("failed to render: %v", err)
	}
	if strings.Contains(out.String(), "<img") || !strings.Contains(out.String(), "No Image Available") {
		t.Errorf("expected placeholder instead of an image, got %s", out.String())
	}
}
