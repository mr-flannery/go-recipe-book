package worker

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

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/adapters/imaging"
	"github.com/mr-flannery/go-recipe-book/src/adapters/llm"
	"github.com/mr-flannery/go-recipe-book/src/adapters/mail"
	"github.com/mr-flannery/go-recipe-book/src/adapters/postgres"
	"github.com/mr-flannery/go-recipe-book/src/adapters/web"
	"github.com/mr-flannery/go-recipe-book/src/adapters/youtube"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/extraction"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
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

// testWorker runs against a real database, with fake servers instead of YouTube and the LLM.
type testWorker struct {
	*Worker
	jobs    *postgres.ExtractionRepository
	recipes *recipes.Service
	// recipeRepo is where recipes stores everything.
	recipeRepo *postgres.RecipeRepository
	users      *accounts.Service
	youtube    *youtube.Source
	llm        *llm.Client
}

func newTestWorker(t *testing.T) (*testWorker, int) {
	t.Helper()
	return newTestWorkerWithYouTubeKey(t, "")
}

func newTestWorkerWithYouTubeKey(t *testing.T, youtubeAPIKey string) (*testWorker, int) {
	t.Helper()
	testDB := testutil.GetTestDatabase(t)
	userID := testDB.SeedUser(t, "worker", "worker@example.com", "hash", false)

	recipeRepo := postgres.NewRecipeRepository(testDB.DB)
	w := &testWorker{
		recipeRepo: recipeRepo,
		jobs:       postgres.NewExtractionRepository(testDB.DB),
		recipes:    recipes.NewService(recipeRepo, imaging.NewProcessor(), nil, time.Now),
		youtube:    youtube.NewSource(youtubeAPIKey),
		llm:        llm.NewClient("unused"),
		users:      accounts.NewService(accounts.ServiceDeps{Repo: postgres.NewAccountRepository(testDB.DB)}),
	}
	w.setMailClient(mail.NewLoggingMailClient())
	return w, userID
}

func (w *testWorker) setMailClient(client mail.MailClient) {
	w.Worker = New(Config{Concurrency: 1, PollInterval: time.Hour}, extraction.NewProcessor(extraction.ProcessorDeps{
		Repo:      w.jobs,
		Recipes:   w.recipes,
		Extractor: w.llm,
		Websites:  web.NewFetcher(),
		Videos:    w.youtube,
		Users:     w.users,
		Notifier:  mail.NewExtractionNotifier(client, "http://localhost"),
		Now:       time.Now,
	}), recipes.NewTranslationProcessor(w.recipeRepo, w.llm, time.Now))
}

// retryNow does what a user does who doesn't want to wait for the next attempt.
func (w *testWorker) retryNow(t *testing.T, jobID, userID int) {
	t.Helper()
	service := extraction.NewService(w.jobs, time.Now)
	if err := service.Retry(context.Background(), domain.Actor{UserID: userID}, jobID); err != nil {
		t.Fatalf("failed to retry job: %v", err)
	}
}

func (w *testWorker) fakeYouTubeStatus(t *testing.T, status int) {
	t.Helper()
	w.youtube.BaseURL = startServer(t, func(rw http.ResponseWriter, r *http.Request) { rw.WriteHeader(status) })
}

func startServer(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server.URL
}

func TestProcessNextJob_SchedulesShortRetryAndKeepsErrorWhenYouTubeRateLimits(t *testing.T) {
	testutil.SkipIfShort(t)
	worker, userID := newTestWorker(t)
	worker.fakeYouTubeStatus(t, http.StatusTooManyRequests)
	ctx := context.Background()

	url := "https://www.youtube.com/watch?v=dQw4w9WgXcQ"
	jobID, err := extraction.NewService(worker.jobs, time.Now).SubmitVideo(ctx, domain.Actor{UserID: userID}, url)
	if err != nil {
		t.Fatalf("failed to create job: %v", err)
	}

	before := time.Now()
	worker.processNextJob(0)

	job, err := worker.jobs.GetJob(ctx, jobID)
	if err != nil {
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
	if !job.IsWaitingForRetry(time.Now()) {
		t.Error("expected job to report waiting for retry")
	}
}

func TestProcessNextJob_DoesNotClaimJobBeforeRetryAfter(t *testing.T) {
	testutil.SkipIfShort(t)
	worker, userID := newTestWorker(t)
	worker.fakeYouTubeStatus(t, http.StatusTooManyRequests)
	ctx := context.Background()

	url := "https://www.youtube.com/watch?v=dQw4w9WgXcQ"
	jobID, err := extraction.NewService(worker.jobs, time.Now).SubmitVideo(ctx, domain.Actor{UserID: userID}, url)
	if err != nil {
		t.Fatalf("failed to create job: %v", err)
	}

	worker.processNextJob(0)
	worker.processNextJob(0)

	job, err := worker.jobs.GetJob(ctx, jobID)
	if err != nil {
		t.Fatalf("failed to load job: %v", err)
	}
	if job.AttemptCount != 1 {
		t.Errorf("expected 1 attempt while waiting for retry, got %d", job.AttemptCount)
	}
}

const testVideoURL = "https://www.youtube.com/watch?v=dQw4w9WgXcQ"

func (w *testWorker) fakeYouTubeAPI(t *testing.T, body string) {
	t.Helper()
	w.youtube.APIBaseURL = startServer(t, func(rw http.ResponseWriter, r *http.Request) { fmt.Fprint(rw, body) })
}

func (w *testWorker) fakeCaptions(t *testing.T, transcript string) {
	t.Helper()
	w.youtube.BaseURL = startServer(t, func(rw http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/captions" {
			fmt.Fprintf(rw, `<transcript><text start="0" dur="1">%s</text></transcript>`, transcript)
			return
		}
		fmt.Fprintf(rw, `"captionTracks":[{"baseUrl":"http://%s/captions","languageCode":"en"}]`, r.Host)
	})
}

type llmRequest struct {
	Messages []struct {
		Content []struct {
			Text     string `json:"text"`
			VideoURL *struct {
				URL string `json:"url"`
			} `json:"video_url"`
		} `json:"content"`
	} `json:"messages"`
	Provider *struct {
		Only []string `json:"only"`
	} `json:"provider"`
}

func (w *testWorker) fakeLLM(t *testing.T, status int, content string) *[]llmRequest {
	t.Helper()
	requests := &[]llmRequest{}
	w.llm.BaseURL = startServer(t, func(rw http.ResponseWriter, r *http.Request) {
		var request llmRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Errorf("failed to decode LLM request: %v", err)
		}
		*requests = append(*requests, request)
		rw.WriteHeader(status)
		json.NewEncoder(rw).Encode(map[string]any{
			"choices": []any{map[string]any{"message": map[string]any{"content": content}}},
		})
	})
	return requests
}

func createVideoJobWithAttempts(t *testing.T, worker *testWorker, userID, attempts int) int {
	t.Helper()
	ctx := context.Background()
	url := testVideoURL
	jobID, err := extraction.NewService(worker.jobs, time.Now).SubmitVideo(ctx, domain.Actor{UserID: userID}, url)
	if err != nil {
		t.Fatalf("failed to create job: %v", err)
	}
	for range attempts {
		if err := worker.jobs.IncrementAttemptCount(ctx, jobID, time.Now()); err != nil {
			t.Fatalf("failed to increment attempt count: %v", err)
		}
	}
	return jobID
}

func jobStatus(t *testing.T, worker *testWorker, jobID int) extraction.JobStatus {
	t.Helper()
	job, err := worker.jobs.GetJob(context.Background(), jobID)
	if err != nil {
		t.Fatalf("failed to load job: %v", err)
	}
	return job.Status
}

// The values that these tests assume for the retry policy of the domain.
const (
	attemptsBeforeVideoLink = 6
	allVideoAttempts        = 9
)

const (
	testRecipeJSON   = `{"title": "Pie", "ingredients_md": "- 1 egg", "instructions_md": "1. Bake"}`
	testMetadataJSON = `{"items": [{"snippet": {"title": "Cappuccino Pie", "description": "113g butter"}}]}`
)

func TestProcessNextJob_CombinesDescriptionAndCaptionsWithDescriptionFirst(t *testing.T) {
	testutil.SkipIfShort(t)
	worker, userID := newTestWorkerWithYouTubeKey(t, "key")
	worker.fakeCaptions(t, "cream the butter slowly")
	worker.fakeYouTubeAPI(t, testMetadataJSON)
	requests := worker.fakeLLM(t, http.StatusOK, testRecipeJSON)
	jobID := createVideoJobWithAttempts(t, worker, userID, 0)

	worker.processNextJob(0)

	if status := jobStatus(t, worker, jobID); status != "completed" {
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
	worker, userID := newTestWorker(t)
	worker.fakeYouTubeStatus(t, http.StatusTooManyRequests)
	requests := worker.fakeLLM(t, http.StatusOK, testRecipeJSON)
	jobID := createVideoJobWithAttempts(t, worker, userID, attemptsBeforeVideoLink-1)

	worker.processNextJob(0)

	if status := jobStatus(t, worker, jobID); status != "pending" {
		t.Errorf("expected status pending, got %q", status)
	}
	if len(*requests) != 0 {
		t.Errorf("expected no LLM request, got %d", len(*requests))
	}
}

func TestProcessNextJob_SendsVideoLinkWithDescriptionAfterFiveRetries(t *testing.T) {
	testutil.SkipIfShort(t)
	worker, userID := newTestWorkerWithYouTubeKey(t, "key")
	worker.fakeYouTubeStatus(t, http.StatusTooManyRequests)
	worker.fakeYouTubeAPI(t, testMetadataJSON)
	requests := worker.fakeLLM(t, http.StatusOK, testRecipeJSON)
	jobID := createVideoJobWithAttempts(t, worker, userID, attemptsBeforeVideoLink)

	worker.processNextJob(0)

	if status := jobStatus(t, worker, jobID); status != "completed" {
		t.Fatalf("expected status completed, got %q", status)
	}
	if len(*requests) != 1 {
		t.Fatalf("expected 1 LLM request, got %d", len(*requests))
	}
	request := (*requests)[0]
	if request.Provider == nil || len(request.Provider.Only) != 1 || request.Provider.Only[0] != "google-ai-studio" {
		t.Errorf("expected request restricted to %s, got %+v", "google-ai-studio", request.Provider)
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
	worker, userID := newTestWorker(t)
	worker.fakeYouTubeStatus(t, http.StatusTooManyRequests)
	worker.fakeLLM(t, http.StatusBadRequest, "")
	jobID := createVideoJobWithAttempts(t, worker, userID, allVideoAttempts-2)

	worker.processNextJob(0)
	if status := jobStatus(t, worker, jobID); status != "pending" {
		t.Fatalf("expected status pending before the last attempt, got %q", status)
	}

	worker.retryNow(t, jobID, userID)
	worker.processNextJob(0)
	if status := jobStatus(t, worker, jobID); status != "failed" {
		t.Errorf("expected status failed after the last attempt, got %q", status)
	}
}

func TestProcessNextJob_KeepsRetryingVideoWhenLLMResponseIsInvalid(t *testing.T) {
	testutil.SkipIfShort(t)
	worker, userID := newTestWorker(t)
	worker.fakeCaptions(t, "cream the butter")
	worker.fakeLLM(t, http.StatusOK, "not json")
	jobID := createVideoJobWithAttempts(t, worker, userID, 2)

	worker.processNextJob(0)

	if status := jobStatus(t, worker, jobID); status != "pending" {
		t.Errorf("expected status pending, got %q", status)
	}
}

type countingMailClient struct{ sent int }

func (c *countingMailClient) SendEmail(ctx context.Context, recipientEmail, recipientName, subject, plainContent string) error {
	c.sent++
	return nil
}

func TestRequeueFailedJobs_RetriesOnceWithoutRepeatingFailureEmail(t *testing.T) {
	testutil.SkipIfShort(t)
	worker, userID := newTestWorker(t)
	worker.fakeYouTubeStatus(t, http.StatusTooManyRequests)
	mailClient := &countingMailClient{}
	worker.setMailClient(mailClient)
	requests := worker.fakeLLM(t, http.StatusBadRequest, "")
	jobID := createVideoJobWithAttempts(t, worker, userID, allVideoAttempts-1)

	worker.processNextJob(0)
	if status := jobStatus(t, worker, jobID); status != "failed" {
		t.Fatalf("expected status failed, got %q", status)
	}

	worker.requeueFailedJobs()
	if status := jobStatus(t, worker, jobID); status != "pending" {
		t.Fatalf("expected status pending after requeue, got %q", status)
	}

	worker.processNextJob(0)
	if status := jobStatus(t, worker, jobID); status != "failed" {
		t.Errorf("expected status failed after daily retry, got %q", status)
	}
	if len(*requests) != 2 {
		t.Errorf("expected 2 LLM requests, got %d", len(*requests))
	}
	if mailClient.sent != 1 {
		t.Errorf("expected 1 failure email, got %d", mailClient.sent)
	}

	worker.retryNow(t, jobID, userID)
	worker.processNextJob(0)
	if mailClient.sent != 2 {
		t.Errorf("expected another failure email after a manual retry, got %d in total", mailClient.sent)
	}
}

func TestRequeueFailedJobs_SkipsJobWhenSameURLWasExtractedByAnotherJob(t *testing.T) {
	testutil.SkipIfShort(t)
	worker, userID := newTestWorker(t)
	ctx := context.Background()
	failedID := createVideoJobWithAttempts(t, worker, userID, 0)
	completedID := createVideoJobWithAttempts(t, worker, userID, 0)
	if err := worker.jobs.SetJobState(ctx, failedID, extraction.JobState{Status: extraction.JobStatusFailed, UpdatedAt: time.Now()}); err != nil {
		t.Fatalf("failed to update job: %v", err)
	}
	if err := worker.jobs.SetJobState(ctx, completedID, extraction.JobState{Status: extraction.JobStatusCompleted, UpdatedAt: time.Now()}); err != nil {
		t.Fatalf("failed to complete job: %v", err)
	}

	worker.requeueFailedJobs()

	if status := jobStatus(t, worker, failedID); status != "failed" {
		t.Errorf("expected job to stay failed, got %q", status)
	}
	if status := jobStatus(t, worker, completedID); status != "completed" {
		t.Errorf("expected job to stay completed, got %q", status)
	}
}

func TestRequeueFailedJobs_SkipsVideoWithoutRecipe(t *testing.T) {
	testutil.SkipIfShort(t)
	worker, userID := newTestWorker(t)
	worker.fakeYouTubeStatus(t, http.StatusTooManyRequests)
	requests := worker.fakeLLM(t, http.StatusOK, `{"title": ""}`)
	jobID := createVideoJobWithAttempts(t, worker, userID, attemptsBeforeVideoLink)

	worker.processNextJob(0)
	worker.requeueFailedJobs()
	worker.processNextJob(0)

	if status := jobStatus(t, worker, jobID); status != "failed" {
		t.Errorf("expected job to stay failed, got %q", status)
	}
	if len(*requests) != 1 {
		t.Errorf("expected exactly 1 paid LLM request, got %d", len(*requests))
	}

	worker.retryNow(t, jobID, userID)
	worker.processNextJob(0)
	if len(*requests) != 2 {
		t.Errorf("expected a manual retry to still work, got %d LLM requests", len(*requests))
	}
}

func TestRequeueFailedJobs_SkipsVideoThatDoesNotExist(t *testing.T) {
	testutil.SkipIfShort(t)
	worker, userID := newTestWorkerWithYouTubeKey(t, "key")
	worker.fakeYouTubeAPI(t, `{"items": []}`)
	requests := worker.fakeLLM(t, http.StatusOK, testRecipeJSON)
	jobID := createVideoJobWithAttempts(t, worker, userID, 1)

	worker.processNextJob(0)
	worker.requeueFailedJobs()

	if status := jobStatus(t, worker, jobID); status != "failed" {
		t.Errorf("expected job to stay failed, got %q", status)
	}
	if len(*requests) != 0 {
		t.Errorf("expected no LLM request, got %d", len(*requests))
	}
}

func saveRecipeForInterruptedJob(t *testing.T, worker *testWorker, jobID, userID int) {
	t.Helper()
	ctx := context.Background()
	if _, err := worker.jobs.ClaimPendingJob(ctx, time.Now()); err != nil {
		t.Fatalf("failed to claim job: %v", err)
	}
	if _, err := worker.recipes.CreateFromExtraction(ctx, jobID, userID, recipes.Draft{Title: "Pie"}); err != nil {
		t.Fatalf("failed to save recipe: %v", err)
	}
}

func assertCompletedWithSingleRecipe(t *testing.T, worker *testWorker, jobID, userID int, llmRequests *[]llmRequest) {
	t.Helper()
	if status := jobStatus(t, worker, jobID); status != "completed" {
		t.Errorf("expected job to be completed, got %q", status)
	}
	recipes, err := worker.recipes.GetByAuthor(context.Background(), userID)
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
	worker, userID := newTestWorker(t)
	worker.fakeCaptions(t, "bake it")
	requests := worker.fakeLLM(t, http.StatusOK, testRecipeJSON)
	jobID := createVideoJobWithAttempts(t, worker, userID, 0)
	saveRecipeForInterruptedJob(t, worker, jobID, userID)
	if _, err := db.Exec("UPDATE extraction_jobs SET updated_at = NOW() - INTERVAL '10 minutes' WHERE id = $1", jobID); err != nil {
		t.Fatalf("failed to age job: %v", err)
	}

	worker.requeueStaleJobs()
	worker.processNextJob(0)

	assertCompletedWithSingleRecipe(t, worker, jobID, userID, requests)
}

func TestProcessNextJob_CompletesRetriedJobWithoutExtractingAgainWhenRecipeWasSaved(t *testing.T) {
	testutil.SkipIfShort(t)
	worker, userID := newTestWorker(t)
	worker.fakeCaptions(t, "bake it")
	requests := worker.fakeLLM(t, http.StatusOK, testRecipeJSON)
	jobID := createVideoJobWithAttempts(t, worker, userID, 0)
	saveRecipeForInterruptedJob(t, worker, jobID, userID)

	if err := worker.jobs.SetJobState(context.Background(), jobID, extraction.JobState{Status: extraction.JobStatusPending, UpdatedAt: time.Now()}); err != nil {
		t.Fatalf("failed to requeue job: %v", err)
	}
	worker.processNextJob(0)

	assertCompletedWithSingleRecipe(t, worker, jobID, userID, requests)
}

func TestProcessNextJob_LinksRecipeToJob(t *testing.T) {
	testutil.SkipIfShort(t)
	worker, userID := newTestWorker(t)
	worker.fakeCaptions(t, "bake it")
	worker.fakeLLM(t, http.StatusOK, testRecipeJSON)
	jobID := createVideoJobWithAttempts(t, worker, userID, 0)

	worker.processNextJob(0)

	job, err := worker.jobs.GetJob(context.Background(), jobID)
	if err != nil {
		t.Fatalf("failed to load job: %v", err)
	}
	if job.Status != "completed" || job.RecipeID == nil || job.RecipeTitle == nil || *job.RecipeTitle != "Pie" {
		t.Errorf("expected a completed job with its recipe, got %+v", job)
	}
}
