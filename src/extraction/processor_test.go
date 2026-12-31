package extraction_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
	"github.com/mr-flannery/go-recipe-book/src/adapters/fakes"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/extraction"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

const (
	videoURL   = "https://www.youtube.com/watch?v=dQw4w9WgXcQ"
	websiteURL = "https://example.com/pie"
)

// world fakes everything around the processor. calls lists the sources that were asked, in order.
type world struct {
	repo          *fakes.ExtractionRepository
	recipeRepo    *fakes.RecipeRepository
	calls         []string
	about         extraction.VideoContext
	savedDraft    recipes.Recipe
	state         extraction.JobState
	prompt        string
	metadata      extraction.VideoMetadata
	metadataErr   error
	transcriptErr error
	audioErr      error
	extractErr    error
	// extractedNumber is used for all times and the calories.
	extractedNumber int
	extractPanic    any
	notifyErr       error
	successMails    int
	failureMails    int
	wasNotifiedSet  bool
}

func newWorld() *world {
	w := &world{extractedNumber: 10}
	w.repo = &fakes.ExtractionRepository{
		SetJobStateFunc: func(_ context.Context, _ int, state extraction.JobState) error {
			w.state = state
			return nil
		},
		SetLLMDataFunc: func(_ context.Context, _ int, prompt, _ string, _ time.Time) error {
			w.prompt = prompt
			return nil
		},
		SetFailureNotifiedAtFunc: func(context.Context, int, time.Time) error {
			w.wasNotifiedSet = true
			return nil
		},
	}
	w.recipeRepo = &fakes.RecipeRepository{
		InsertRecipeFunc: func(_ context.Context, recipe recipes.Recipe) (int, error) {
			w.savedDraft = recipe
			return 42, nil
		},
	}
	return w
}

func (w *world) process(job extraction.Job) extraction.Result {
	job.ID, job.UserID = 1, owner.UserID
	job.Status = extraction.JobStatusProcessing
	return extraction.NewProcessor(extraction.ProcessorDeps{
		Repo:      w.repo,
		Recipes:   recipes.NewService(w.recipeRepo, noImages{}, nil, clock),
		Extractor: w,
		Websites:  w,
		Videos:    w,
		Users:     w,
		Notifier:  w,
		Now:       clock,
	}).Process(context.Background(), job)
}

type noImages struct{ recipes.ImageProcessor }

func (noImages) WithThumbnailGenerator(_ context.Context, use func(recipes.ThumbnailGenerator) error) error {
	return use(nil)
}

func (w *world) extracted(source string) (string, *extraction.ExtractedRecipe, error) {
	w.calls = append(w.calls, source)
	if w.extractPanic != nil {
		panic(w.extractPanic)
	}
	if w.extractErr != nil {
		return "prompt", nil, w.extractErr
	}
	number := w.extractedNumber
	return "prompt", &extraction.ExtractedRecipe{Title: "Pie", PrepTimeMinutes: &number, CookTimeMinutes: &number, CaloriesPerServing: &number, SuggestedTags: []string{"Dessert"}, Confidence: 0.9}, nil
}

func (w *world) FromWebsite(context.Context, string) (string, *extraction.ExtractedRecipe, error) {
	return w.extracted("llm website")
}

func (w *world) FromImage(context.Context, []byte) (string, *extraction.ExtractedRecipe, error) {
	return w.extracted("llm image")
}

func (w *world) FromTranscript(_ context.Context, _ string, about extraction.VideoContext) (string, *extraction.ExtractedRecipe, error) {
	w.about = about
	return w.extracted("llm transcript")
}

func (w *world) FromAudio(_ context.Context, _ []byte, about extraction.VideoContext) (string, *extraction.ExtractedRecipe, error) {
	w.about = about
	return w.extracted("llm audio")
}

func (w *world) FromVideoLink(_ context.Context, _ string, about extraction.VideoContext) (string, *extraction.ExtractedRecipe, error) {
	w.about = about
	return w.extracted("llm video link")
}

func (w *world) Fetch(_ context.Context, url string) (extraction.WebPage, error) {
	w.calls = append(w.calls, "fetch "+url)
	if strings.Contains(url, "broken") {
		return extraction.WebPage{}, extraction.ErrPageNotFound
	}
	if strings.Contains(url, "archived") {
		return extraction.WebPage{URL: "https://archive.example.com", Content: "content"}, nil
	}
	return extraction.WebPage{URL: url, Content: "content"}, nil
}

func (w *world) Metadata(context.Context, string) (extraction.VideoMetadata, error) {
	return w.metadata, w.metadataErr
}

func (w *world) Transcript(context.Context, string, []string) (string, error) {
	w.calls = append(w.calls, "transcript")
	return "transcript", w.transcriptErr
}

func (w *world) Audio(context.Context, string) ([]byte, error) {
	w.calls = append(w.calls, "audio")
	return []byte("mp3"), w.audioErr
}

func (w *world) ActiveUser(_ context.Context, userID int) (accounts.User, error) {
	return accounts.User{ID: userID, Email: "owner@example.com"}, nil
}

func (w *world) ExtractionSucceeded(context.Context, accounts.User, int, string) error {
	w.successMails++
	return w.notifyErr
}

func (w *world) ExtractionFailed(context.Context, accounts.User, int, string) error {
	w.failureMails++
	return w.notifyErr
}

func websiteJob(url string, attempts int) extraction.Job {
	return extraction.Job{JobType: extraction.JobTypeWebsite, InputURL: &url, AttemptCount: attempts}
}

func videoJob(attempts int) extraction.Job {
	url := videoURL
	return extraction.Job{JobType: extraction.JobTypeVideo, InputURL: &url, AttemptCount: attempts}
}

func TestProcess_SavesRecipeCompletesJobAndNotifiesUser(t *testing.T) {
	w := newWorld()
	result := w.process(websiteJob(websiteURL, 0))

	if result.Err != nil || result.Recipe == nil || result.Recipe.ID != 42 || result.Confidence != 0.9 || result.ArchiveURL != "" {
		t.Fatalf("unexpected result: %+v", result)
	}
	if w.savedDraft.Title != "Pie" || w.savedDraft.Source != websiteURL || w.savedDraft.CookTime != 10 || w.savedDraft.AuthorID != owner.UserID {
		t.Errorf("unexpected recipe: %+v", w.savedDraft)
	}
	if !w.state.IsCompleted() || w.state.CompletedAt == nil || !w.state.CompletedAt.Equal(now) {
		t.Errorf("unexpected state: %+v", w.state)
	}
	if w.prompt != "prompt" || w.successMails != 1 || w.failureMails != 0 {
		t.Errorf("unexpected prompt %q, %d success mails, %d failure mails", w.prompt, w.successMails, w.failureMails)
	}
}

func TestProcess_LeavesNumbersEmptyWhenExtractedOnesAreNegative(t *testing.T) {
	w := newWorld()
	w.extractedNumber = -1
	result := w.process(websiteJob(websiteURL, 0))

	if result.Err != nil || !w.state.IsCompleted() {
		t.Fatalf("unexpected result: %+v", result)
	}
	if recipe := w.savedDraft; recipe.PrepTime != 0 || recipe.CookTime != 0 || recipe.Calories != 0 {
		t.Errorf("expected no times and calories, got %+v", recipe)
	}
}

func TestProcess_ReportsArchivedCopy(t *testing.T) {
	result := newWorld().process(websiteJob("https://archived.example.org", 0))
	if result.Err != nil || result.ArchiveURL != "https://archive.example.com" {
		t.Errorf("unexpected result: %+v", result)
	}
}

func TestProcess_CompletesJobWithoutExtractingAgainWhenRecipeWasSaved(t *testing.T) {
	w := newWorld()
	w.recipeRepo.GetRecipeByExtractionJobFunc = func(context.Context, int) (recipes.Recipe, error) {
		return recipes.Recipe{ID: 42, Title: "Pie"}, nil
	}
	result := w.process(websiteJob(websiteURL, 0))
	if result.Err != nil || len(w.calls) != 0 || !w.state.IsCompleted() || w.successMails != 1 {
		t.Errorf("unexpected result %+v, calls %v, state %+v", result, w.calls, w.state)
	}
}

func TestProcess_ChoosesVideoSourceByAvailabilityAndAttempt(t *testing.T) {
	blocked := extraction.TechnicalErrorf("video page returned status 429")
	tests := []struct {
		name          string
		attempts      int
		transcriptErr error
		want          []string
	}{
		{"captions first", 0, nil, []string{"transcript", "llm transcript"}},
		{"audio without captions", 0, extraction.ErrNoCaptions, []string{"transcript", "audio", "llm audio"}},
		{"no audio if captions fail otherwise", 0, blocked, []string{"transcript"}},
		{"captions on the fifth retry", 5, nil, []string{"transcript", "llm transcript"}},
		{"video link after five retries", 6, nil, []string{"llm video link"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld()
			w.transcriptErr = tt.transcriptErr
			w.process(videoJob(tt.attempts))
			if !slices.Equal(w.calls, tt.want) {
				t.Errorf("expected calls %v, got %v", tt.want, w.calls)
			}
		})
	}
}

func TestProcess_AddsRecipesLinkedInVideoDescription(t *testing.T) {
	w := newWorld()
	w.metadata = extraction.VideoMetadata{Title: "Pie", Description: "Full recipe: https://example.com/recipe/pie. Broken: https://broken.example.com/recipe Shop: https://example.com/shop"}
	w.process(videoJob(0))

	want := []extraction.WebPage{{URL: "https://example.com/recipe/pie", Content: "content"}}
	if w.about.VideoMetadata != w.metadata || !slices.Equal(w.about.LinkedPages, want) {
		t.Errorf("expected metadata with pages %v, got %+v", want, w.about)
	}
}

func TestProcess_ContinuesWithoutMetadataUnlessVideoDoesNotExist(t *testing.T) {
	w := newWorld()
	w.metadataErr = errors.New("page could not be parsed")
	if result := w.process(videoJob(0)); result.Err != nil {
		t.Errorf("expected the recipe to be extracted, got %v", result.Err)
	}

	w = newWorld()
	w.metadataErr = extraction.ErrVideoNotFound
	result := w.process(videoJob(1))
	if !errors.Is(result.Err, extraction.ErrVideoNotFound) || len(w.calls) != 0 {
		t.Errorf("expected no extraction, got %v, calls %v", result.Err, w.calls)
	}
	if !w.state.IsFailed() || !w.state.FailedPermanently {
		t.Errorf("expected a permanent failure, got %+v", w.state)
	}
}

func TestProcess_KeepsRetryingVideoUntilVideoLinkHasNoRecipe(t *testing.T) {
	w := newWorld()
	w.extractErr = extraction.ErrNoRecipe
	w.process(videoJob(3))
	if !w.state.IsWaitingForRetry(now) {
		t.Errorf("expected captions without a recipe to be retried, got %+v", w.state)
	}

	w.process(videoJob(6))
	if !w.state.IsFailed() || !w.state.FailedPermanently {
		t.Errorf("expected a permanent failure, got %+v", w.state)
	}
	if w.prompt != "prompt" {
		t.Error("expected the prompt of the failed attempt to be kept")
	}
}

func TestProcess_NotifiesAboutFailureAndRemembersItOnlyIfMailWasSent(t *testing.T) {
	for _, notifyErr := range []error{nil, errors.New("mail server is down")} {
		w := newWorld()
		w.notifyErr = notifyErr
		result := w.process(websiteJob("https://broken.example.com", 1))

		if !errors.Is(result.Err, extraction.ErrPageNotFound) || !result.Failure.State.IsFailed() || w.successMails != 0 || w.failureMails != 1 {
			t.Errorf("unexpected result %+v, %d success mails, %d failure mails", result, w.successMails, w.failureMails)
		}
		if w.wasNotifiedSet != (notifyErr == nil) {
			t.Errorf("mail error %v: wasNotifiedSet = %v", notifyErr, w.wasNotifiedSet)
		}
	}
}

func TestProcess_FailsWhenInputIsMissing(t *testing.T) {
	for _, jobType := range []extraction.JobType{extraction.JobTypeWebsite, extraction.JobTypeVideo, extraction.JobTypeImage, "unknown"} {
		if result := newWorld().process(extraction.Job{JobType: jobType}); result.Err == nil {
			t.Errorf("%s: expected an error", jobType)
		}
	}
}

func TestRequeueStale_UsesThresholdOfStuckJobs(t *testing.T) {
	processor := extraction.NewProcessor(extraction.ProcessorDeps{
		Now: clock,
		Repo: &fakes.ExtractionRepository{RequeueStaleJobsFunc: func(_ context.Context, staleBefore, at time.Time) (int, error) {
			if !staleBefore.Equal(now.Add(-extraction.StaleJobThreshold)) || !at.Equal(now) {
				t.Errorf("unexpected times: %v, %v", staleBefore, at)
			}
			return 0, domain.ErrNotFound
		}},
	})
	_, _ = processor.RequeueStale(context.Background())
}

func TestProcess_FailsJobPermanentlyWhenExtractionKeepsPanicking(t *testing.T) {
	jobs := map[string]func(attempts int) extraction.Job{
		"website": func(attempts int) extraction.Job { return websiteJob(websiteURL, attempts) },
		"video":   videoJob,
	}
	for name, newJob := range jobs {
		t.Run(name, func(t *testing.T) {
			w := newWorld()
			w.extractPanic = "index out of range"

			w.process(newJob(0))
			if w.state.Status != extraction.JobStatusPending || w.failureMails != 0 {
				t.Errorf("expected one retry without a mail, got %+v and %d mails", w.state, w.failureMails)
			}

			result := w.process(newJob(1))
			if w.state.Status != extraction.JobStatusFailed || !w.state.FailedPermanently || w.failureMails != 1 {
				t.Errorf("expected a permanent failure with one mail, got %+v and %d mails", w.state, w.failureMails)
			}
			if result.Err == nil || strings.Contains(result.Err.Error(), "index out of range") {
				t.Errorf("expected an error that hides the cause from the user, got %v", result.Err)
			}
		})
	}
}
