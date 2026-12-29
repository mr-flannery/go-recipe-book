package extraction

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/mail"
	"github.com/mr-flannery/go-recipe-book/src/models"
	"github.com/mr-flannery/go-recipe-book/src/store/postgres"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

func TestMain(m *testing.M) {
	if testutil.IsShortMode() {
		os.Exit(m.Run())
	}
	testutil.SetupSharedTestDatabase()
	code := m.Run()
	testutil.TeardownSharedTestDatabase()
	os.Exit(code)
}

func newTestWorker(t *testing.T) (*Worker, *postgres.ExtractionJobStore, int) {
	t.Helper()
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "worker", "worker@example.com", "hash", false)

	jobStore := postgres.NewExtractionJobStore(testDB.DB)
	worker := NewWorker(
		WorkerConfig{Concurrency: 1, PollInterval: time.Hour, OpenRouterAPIKey: "unused"},
		jobStore,
		postgres.NewRecipeStore(testDB.DB),
		postgres.NewTagStore(testDB.DB),
		postgres.NewAuthStore(testDB.DB),
		mail.NewLoggingMailClient(),
	)
	return worker, jobStore, userID
}

func fakeYouTube(t *testing.T, status int) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
	}))
	t.Cleanup(server.Close)

	original := youtubeBaseURL
	youtubeBaseURL = server.URL
	t.Cleanup(func() { youtubeBaseURL = original })
}

func TestProcessNextJob_SchedulesShortRetryAndKeepsErrorWhenYouTubeRateLimits(t *testing.T) {
	testutil.SkipIfShort(t)
	fakeYouTube(t, http.StatusTooManyRequests)
	worker, jobStore, userID := newTestWorker(t)
	ctx := context.Background()

	url := "https://www.youtube.com/watch?v=dQw4w9WgXcQ"
	jobID, err := jobStore.Create(ctx, userID, "video", &url, nil)
	if err != nil {
		t.Fatalf("failed to create job: %v", err)
	}

	before := time.Now()
	worker.processNextJob(0)

	job, err := jobStore.GetByID(ctx, jobID)
	if err != nil || job == nil {
		t.Fatalf("failed to load job: %v", err)
	}

	if job.Status != "pending" {
		t.Errorf("expected status pending, got %q", job.Status)
	}
	if job.RetryAfter == nil {
		t.Fatal("expected retry_after to be set")
	}
	if delay := job.RetryAfter.Sub(before); delay > 2*time.Minute {
		t.Errorf("expected first retry within 2 minutes, got %s", delay)
	}
	if job.ErrorMessage == nil || !strings.Contains(*job.ErrorMessage, "429") {
		t.Errorf("expected error message mentioning 429 to be kept, got %v", job.ErrorMessage)
	}
	if !job.IsWaitingForRetry() {
		t.Error("expected job to report waiting for retry")
	}
}

func TestProcessNextJob_DoesNotClaimJobBeforeRetryAfter(t *testing.T) {
	testutil.SkipIfShort(t)
	fakeYouTube(t, http.StatusTooManyRequests)
	worker, jobStore, userID := newTestWorker(t)
	ctx := context.Background()

	url := "https://www.youtube.com/watch?v=dQw4w9WgXcQ"
	jobID, err := jobStore.Create(ctx, userID, "video", &url, nil)
	if err != nil {
		t.Fatalf("failed to create job: %v", err)
	}

	worker.processNextJob(0)
	worker.processNextJob(0)

	job, err := jobStore.GetByID(ctx, jobID)
	if err != nil || job == nil {
		t.Fatalf("failed to load job: %v", err)
	}
	if job.AttemptCount != 1 {
		t.Errorf("expected 1 attempt while waiting for retry, got %d", job.AttemptCount)
	}
}

func TestTechnicalRetryDelay_GrowsAndCapsPerJobType(t *testing.T) {
	cases := []struct {
		jobType string
		attempt int
		want    time.Duration
	}{
		{"website", 1, time.Minute},
		{"website", 2, 5 * time.Minute},
		{"website", 3, 15 * time.Minute},
		{"website", 4, time.Hour},
		{"image", 10, time.Hour},
		{"video", 1, time.Minute},
		{"video", 2, 2 * time.Minute},
		{"video", 3, 5 * time.Minute},
		{"video", 4, 10 * time.Minute},
		{"video", 5, 15 * time.Minute},
		{"video", 10, 15 * time.Minute},
	}
	for _, c := range cases {
		if got := technicalRetryDelay(c.jobType, c.attempt); got != c.want {
			t.Errorf("%s attempt %d: expected %s, got %s", c.jobType, c.attempt, c.want, got)
		}
	}
}

const testVideoURL = "https://www.youtube.com/watch?v=dQw4w9WgXcQ"

func fakeYouTubeAPI(t *testing.T, status int, body string) *http.Header {
	t.Helper()
	received := &http.Header{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*received = r.Header.Clone()
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	original := youtubeAPIBaseURL
	youtubeAPIBaseURL = server.URL
	t.Cleanup(func() { youtubeAPIBaseURL = original })
	return received
}

func fakeYouTubeWithCaptions(t *testing.T, transcript string) {
	t.Helper()
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/captions" {
			fmt.Fprintf(w, `<transcript><text start="0" dur="1">%s</text></transcript>`, transcript)
			return
		}
		fmt.Fprintf(w, `"captionTracks":[{"baseUrl":"%s/captions","languageCode":"en"}]`, server.URL)
	}))
	t.Cleanup(server.Close)

	original := youtubeBaseURL
	youtubeBaseURL = server.URL
	t.Cleanup(func() { youtubeBaseURL = original })
}

func fakeLLM(t *testing.T, worker *Worker, status int, content string) *[]chatRequest {
	t.Helper()
	requests := &[]chatRequest{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request chatRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("failed to decode LLM request: %v", err)
		}
		*requests = append(*requests, request)
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": content}}},
		})
	}))
	t.Cleanup(server.Close)
	worker.llmClient.baseURL = server.URL
	return requests
}

func createVideoJobWithAttempts(t *testing.T, jobStore *postgres.ExtractionJobStore, userID, attempts int) int {
	t.Helper()
	ctx := context.Background()
	url := testVideoURL
	jobID, err := jobStore.Create(ctx, userID, "video", &url, nil)
	if err != nil {
		t.Fatalf("failed to create job: %v", err)
	}
	for range attempts {
		if err := jobStore.IncrementAttemptCount(ctx, jobID); err != nil {
			t.Fatalf("failed to increment attempt count: %v", err)
		}
	}
	return jobID
}

func jobStatus(t *testing.T, jobStore *postgres.ExtractionJobStore, jobID int) string {
	t.Helper()
	job, err := jobStore.GetByID(context.Background(), jobID)
	if err != nil || job == nil {
		t.Fatalf("failed to load job: %v", err)
	}
	return job.Status
}

const (
	testRecipeJSON   = `{"title": "Pie", "ingredients_md": "- 1 egg", "instructions_md": "1. Bake"}`
	testMetadataJSON = `{"items": [{"snippet": {"title": "Cappuccino Pie", "description": "113g butter"}}]}`
)

func TestProcessNextJob_CombinesDescriptionAndCaptionsWithDescriptionFirst(t *testing.T) {
	testutil.SkipIfShort(t)
	fakeYouTubeWithCaptions(t, "cream the butter slowly")
	fakeYouTubeAPI(t, http.StatusOK, testMetadataJSON)
	worker, jobStore, userID := newTestWorker(t)
	worker.config.YouTubeAPIKey = "key"
	requests := fakeLLM(t, worker, http.StatusOK, testRecipeJSON)
	jobID := createVideoJobWithAttempts(t, jobStore, userID, 0)

	worker.processNextJob(0)

	if status := jobStatus(t, jobStore, jobID); status != "completed" {
		t.Fatalf("expected status completed, got %q", status)
	}
	if len(*requests) != 1 {
		t.Fatalf("expected 1 LLM request, got %d", len(*requests))
	}
	prompt := (*requests)[0].Messages[0].Content[0].Text
	description := strings.Index(prompt, "113g butter")
	captions := strings.Index(prompt, "cream the butter slowly")
	if description < 0 || captions < 0 || description > captions {
		t.Errorf("expected description before captions, got positions %d and %d", description, captions)
	}
}

func TestProcessNextJob_KeepsUsingCaptionsOnFifthRetry(t *testing.T) {
	testutil.SkipIfShort(t)
	fakeYouTube(t, http.StatusTooManyRequests)
	worker, jobStore, userID := newTestWorker(t)
	requests := fakeLLM(t, worker, http.StatusOK, testRecipeJSON)
	jobID := createVideoJobWithAttempts(t, jobStore, userID, videoSourceRetries)

	worker.processNextJob(0)

	if status := jobStatus(t, jobStore, jobID); status != "pending" {
		t.Errorf("expected status pending, got %q", status)
	}
	if len(*requests) != 0 {
		t.Errorf("expected no LLM request, got %d", len(*requests))
	}
}

func TestProcessNextJob_SendsVideoLinkWithDescriptionAfterFiveRetries(t *testing.T) {
	testutil.SkipIfShort(t)
	fakeYouTube(t, http.StatusTooManyRequests)
	fakeYouTubeAPI(t, http.StatusOK, testMetadataJSON)
	worker, jobStore, userID := newTestWorker(t)
	worker.config.YouTubeAPIKey = "key"
	requests := fakeLLM(t, worker, http.StatusOK, testRecipeJSON)
	jobID := createVideoJobWithAttempts(t, jobStore, userID, videoSourceRetries+1)

	worker.processNextJob(0)

	if status := jobStatus(t, jobStore, jobID); status != "completed" {
		t.Fatalf("expected status completed, got %q", status)
	}
	if len(*requests) != 1 {
		t.Fatalf("expected 1 LLM request, got %d", len(*requests))
	}
	request := (*requests)[0]
	if request.Provider == nil || len(request.Provider.Only) != 1 || request.Provider.Only[0] != youtubeURLProvider {
		t.Errorf("expected request restricted to %s, got %+v", youtubeURLProvider, request.Provider)
	}
	content := request.Messages[0].Content
	if !strings.Contains(content[0].Text, "113g butter") {
		t.Error("expected prompt to contain the video description")
	}
	if len(content) != 2 || content[1].VideoURL == nil || content[1].VideoURL.URL != testVideoURL {
		t.Errorf("expected video link content part, got %+v", content)
	}
}

func TestProcessNextJob_FailsJobWhenVideoLinkAttemptsAreExhausted(t *testing.T) {
	testutil.SkipIfShort(t)
	fakeYouTube(t, http.StatusTooManyRequests)
	worker, jobStore, userID := newTestWorker(t)
	fakeLLM(t, worker, http.StatusBadRequest, "")
	jobID := createVideoJobWithAttempts(t, jobStore, userID, maxVideoAttempts-2)

	worker.processNextJob(0)
	if status := jobStatus(t, jobStore, jobID); status != "pending" {
		t.Fatalf("expected status pending before the last attempt, got %q", status)
	}

	if err := jobStore.ResetForRetry(context.Background(), jobID); err != nil {
		t.Fatalf("failed to clear retry delay: %v", err)
	}
	worker.processNextJob(0)
	if status := jobStatus(t, jobStore, jobID); status != "failed" {
		t.Errorf("expected status failed after the last attempt, got %q", status)
	}
}

func TestProcessNextJob_KeepsRetryingVideoWhenLLMResponseIsInvalid(t *testing.T) {
	testutil.SkipIfShort(t)
	fakeYouTubeWithCaptions(t, "cream the butter")
	worker, jobStore, userID := newTestWorker(t)
	fakeLLM(t, worker, http.StatusOK, "not json")
	jobID := createVideoJobWithAttempts(t, jobStore, userID, maxAutoRetries+1)

	worker.processNextJob(0)

	if status := jobStatus(t, jobStore, jobID); status != "pending" {
		t.Errorf("expected status pending, got %q", status)
	}
}

func TestFetchVideoMetadata_SendsAPIKeyOnlyAsHeader(t *testing.T) {
	header := fakeYouTubeAPI(t, http.StatusOK, testMetadataJSON)

	metadata, err := FetchVideoMetadata("dQw4w9WgXcQ", "secret-key")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if metadata.Title != "Cappuccino Pie" || metadata.Description != "113g butter" {
		t.Errorf("unexpected metadata: %+v", metadata)
	}
	if got := header.Get("X-Goog-Api-Key"); got != "secret-key" {
		t.Errorf("expected API key header, got %q", got)
	}
}

func TestFetchVideoMetadata_ReadsVideoPageWhenAPIFails(t *testing.T) {
	fakeYouTubeAPI(t, http.StatusForbidden, "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`"title":"From page","shortDescription":"page description"`))
	}))
	t.Cleanup(server.Close)
	original := youtubeBaseURL
	youtubeBaseURL = server.URL
	t.Cleanup(func() { youtubeBaseURL = original })

	metadata, err := FetchVideoMetadata("dQw4w9WgXcQ", "key")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if metadata.Description != "page description" {
		t.Errorf("expected description from video page, got %q", metadata.Description)
	}
}

type countingMailClient struct{ sent int }

func (c *countingMailClient) SendEmail(ctx context.Context, recipientEmail, recipientName, subject, plainContent string) error {
	c.sent++
	return nil
}

func TestRequeueFailedJobs_RetriesOnceWithoutRepeatingFailureEmail(t *testing.T) {
	testutil.SkipIfShort(t)
	fakeYouTube(t, http.StatusTooManyRequests)
	worker, jobStore, userID := newTestWorker(t)
	mailClient := &countingMailClient{}
	worker.mailClient = mailClient
	requests := fakeLLM(t, worker, http.StatusBadRequest, "")
	jobID := createVideoJobWithAttempts(t, jobStore, userID, maxVideoAttempts-1)

	worker.processNextJob(0)
	if status := jobStatus(t, jobStore, jobID); status != "failed" {
		t.Fatalf("expected status failed, got %q", status)
	}

	worker.requeueFailedJobs()
	if status := jobStatus(t, jobStore, jobID); status != "pending" {
		t.Fatalf("expected status pending after requeue, got %q", status)
	}

	worker.processNextJob(0)
	if status := jobStatus(t, jobStore, jobID); status != "failed" {
		t.Errorf("expected status failed after daily retry, got %q", status)
	}
	if len(*requests) != 2 {
		t.Errorf("expected 2 LLM requests, got %d", len(*requests))
	}
	if mailClient.sent != 1 {
		t.Errorf("expected 1 failure email, got %d", mailClient.sent)
	}

	if err := jobStore.ResetForRetry(context.Background(), jobID); err != nil {
		t.Fatalf("failed to reset job: %v", err)
	}
	worker.processNextJob(0)
	if mailClient.sent != 2 {
		t.Errorf("expected another failure email after a manual retry, got %d in total", mailClient.sent)
	}
}

func TestRequeueFailedJobs_SkipsJobWhenSameURLWasExtractedByAnotherJob(t *testing.T) {
	testutil.SkipIfShort(t)
	worker, jobStore, userID := newTestWorker(t)
	ctx := context.Background()
	failedID := createVideoJobWithAttempts(t, jobStore, userID, 0)
	completedID := createVideoJobWithAttempts(t, jobStore, userID, 0)
	message := "failed"
	if err := jobStore.UpdateStatus(ctx, failedID, "failed", &message); err != nil {
		t.Fatalf("failed to update job: %v", err)
	}
	if err := jobStore.MarkCompleted(ctx, completedID); err != nil {
		t.Fatalf("failed to complete job: %v", err)
	}

	worker.requeueFailedJobs()

	if status := jobStatus(t, jobStore, failedID); status != "failed" {
		t.Errorf("expected job to stay failed, got %q", status)
	}
	if status := jobStatus(t, jobStore, completedID); status != "completed" {
		t.Errorf("expected job to stay completed, got %q", status)
	}
}

func TestNextDailyRetry_ReturnsNextFourOClockUTC(t *testing.T) {
	cases := []struct{ now, want string }{
		{"2026-12-28T03:59:00Z", "2026-12-28T04:00:00Z"},
		{"2026-12-28T04:00:00Z", "2026-12-29T04:00:00Z"},
		{"2026-12-31T23:00:00Z", "2027-01-01T04:00:00Z"},
		{"2026-12-28T04:30:00+01:00", "2026-12-28T04:00:00Z"},
	}
	for _, c := range cases {
		now, err := time.Parse(time.RFC3339, c.now)
		if err != nil {
			t.Fatal(err)
		}
		if got := nextDailyRetry(now).Format(time.RFC3339); got != c.want {
			t.Errorf("%s: expected %s, got %s", c.now, c.want, got)
		}
	}
}

func TestRequeueFailedJobs_SkipsVideoWithoutRecipe(t *testing.T) {
	testutil.SkipIfShort(t)
	fakeYouTube(t, http.StatusTooManyRequests)
	worker, jobStore, userID := newTestWorker(t)
	requests := fakeLLM(t, worker, http.StatusOK, `{"title": ""}`)
	jobID := createVideoJobWithAttempts(t, jobStore, userID, videoSourceRetries+1)

	worker.processNextJob(0)
	worker.requeueFailedJobs()
	worker.processNextJob(0)

	if status := jobStatus(t, jobStore, jobID); status != "failed" {
		t.Errorf("expected job to stay failed, got %q", status)
	}
	if len(*requests) != 1 {
		t.Errorf("expected exactly 1 paid LLM request, got %d", len(*requests))
	}

	if err := jobStore.ResetForRetry(context.Background(), jobID); err != nil {
		t.Fatalf("failed to reset job: %v", err)
	}
	worker.processNextJob(0)
	if len(*requests) != 2 {
		t.Errorf("expected a manual retry to still work, got %d LLM requests", len(*requests))
	}
}

func TestRequeueFailedJobs_SkipsVideoThatDoesNotExist(t *testing.T) {
	testutil.SkipIfShort(t)
	fakeYouTubeAPI(t, http.StatusOK, `{"items": []}`)
	worker, jobStore, userID := newTestWorker(t)
	worker.config.YouTubeAPIKey = "key"
	requests := fakeLLM(t, worker, http.StatusOK, testRecipeJSON)
	jobID := createVideoJobWithAttempts(t, jobStore, userID, maxAutoRetries)

	worker.processNextJob(0)
	worker.requeueFailedJobs()

	if status := jobStatus(t, jobStore, jobID); status != "failed" {
		t.Errorf("expected job to stay failed, got %q", status)
	}
	if len(*requests) != 0 {
		t.Errorf("expected no LLM request, got %d", len(*requests))
	}
}

func TestIsPermanentFailure_DistinguishesCauses(t *testing.T) {
	_, invalidJSON := parseRecipeResponse("not json")
	_, noRecipe := parseRecipeResponse(`{"title": ""}`)
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"no recipe", noRecipe, true},
		{"invalid JSON wrapped as technical", &TechnicalError{cause: invalidJSON}, true},
		{"video not found", ErrVideoNotFound, true},
		{"rate limit", technicalErrorf("video page returned status 429"), false},
		{"blocked website", fmt.Errorf("%w x: status 403", ErrFetchFailed), false},
		{"unconfirmed unavailable video", ErrVideoUnavailable, false},
	}
	for _, c := range cases {
		if got := isPermanentFailure(c.err); got != c.want {
			t.Errorf("%s: expected %v, got %v", c.name, c.want, got)
		}
	}
}

func saveRecipeForInterruptedJob(t *testing.T, worker *Worker, jobID, userID int) {
	t.Helper()
	ctx := context.Background()
	if _, err := worker.jobStore.ClaimPendingJob(ctx); err != nil {
		t.Fatalf("failed to claim job: %v", err)
	}
	if _, err := worker.recipeStore.Save(ctx, models.Recipe{Title: "Pie", AuthorID: userID, ExtractionJobID: &jobID}, nil); err != nil {
		t.Fatalf("failed to save recipe: %v", err)
	}
}

func assertCompletedWithSingleRecipe(t *testing.T, worker *Worker, jobStore *postgres.ExtractionJobStore, jobID int, llmRequests *[]chatRequest) {
	t.Helper()
	if status := jobStatus(t, jobStore, jobID); status != "completed" {
		t.Errorf("expected job to be completed, got %q", status)
	}
	recipes, err := worker.recipeStore.GetAll(context.Background())
	if err != nil {
		t.Fatalf("failed to get recipes: %v", err)
	}
	if len(recipes) != 1 {
		t.Errorf("expected 1 recipe, got %d", len(recipes))
	}
	if len(*llmRequests) != 0 {
		t.Errorf("expected no LLM requests, got %d", len(*llmRequests))
	}
}

func TestProcessNextJob_CompletesStaleJobWithoutExtractingAgainWhenRecipeWasSaved(t *testing.T) {
	testutil.SkipIfShort(t)
	db := testutil.GetTestDatabase(t).DB
	worker, jobStore, userID := newTestWorker(t)
	fakeYouTubeWithCaptions(t, "bake it")
	requests := fakeLLM(t, worker, http.StatusOK, testRecipeJSON)
	jobID := createVideoJobWithAttempts(t, jobStore, userID, 0)
	saveRecipeForInterruptedJob(t, worker, jobID, userID)
	if _, err := db.Exec("UPDATE extraction_jobs SET updated_at = NOW() - INTERVAL '10 minutes' WHERE id = $1", jobID); err != nil {
		t.Fatalf("failed to age job: %v", err)
	}

	worker.requeueStaleJobs()
	worker.processNextJob(0)

	assertCompletedWithSingleRecipe(t, worker, jobStore, jobID, requests)
}

func TestProcessNextJob_CompletesRetriedJobWithoutExtractingAgainWhenRecipeWasSaved(t *testing.T) {
	testutil.SkipIfShort(t)
	worker, jobStore, userID := newTestWorker(t)
	fakeYouTubeWithCaptions(t, "bake it")
	requests := fakeLLM(t, worker, http.StatusOK, testRecipeJSON)
	jobID := createVideoJobWithAttempts(t, jobStore, userID, 0)
	saveRecipeForInterruptedJob(t, worker, jobID, userID)

	if err := jobStore.ResetForRetry(context.Background(), jobID); err != nil {
		t.Fatalf("failed to reset job: %v", err)
	}
	worker.processNextJob(0)

	assertCompletedWithSingleRecipe(t, worker, jobStore, jobID, requests)
}

func TestProcessNextJob_LinksRecipeToJob(t *testing.T) {
	testutil.SkipIfShort(t)
	worker, jobStore, userID := newTestWorker(t)
	fakeYouTubeWithCaptions(t, "bake it")
	fakeLLM(t, worker, http.StatusOK, testRecipeJSON)
	jobID := createVideoJobWithAttempts(t, jobStore, userID, 0)

	worker.processNextJob(0)

	job, err := jobStore.GetByID(context.Background(), jobID)
	if err != nil {
		t.Fatalf("failed to load job: %v", err)
	}
	if job.Status != "completed" || job.RecipeID == nil || job.RecipeTitle == nil || *job.RecipeTitle != "Pie" {
		t.Errorf("expected a completed job with its recipe, got %+v", job)
	}
}
