package extraction

import (
	"context"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/accounts"
)

// Repository stores jobs and feedback. Methods that look up a single item return
// domain.ErrNotFound if it doesn't exist.
type Repository interface {
	InsertJob(ctx context.Context, job Job) (int, error)
	GetJob(ctx context.Context, id int) (Job, error)
	// ListJobs returns the newest jobs first.
	ListJobs(ctx context.Context, filter JobFilter, limit, offset int) ([]Job, error)
	CountJobs(ctx context.Context, filter JobFilter) (int, error)

	// ClaimPendingJob marks the oldest pending job that isn't waiting for a retry as
	// processing. It is one statement, so that no two workers get the same job.
	ClaimPendingJob(ctx context.Context, now time.Time) (Job, error)
	// SetJobState is for the worker that is running the job.
	SetJobState(ctx context.Context, id int, state JobState) error
	// SetJobStateIfUnchanged does nothing and returns false if the job no longer has the
	// status and update time of expected, e.g. because a worker has claimed it meanwhile.
	SetJobStateIfUnchanged(ctx context.Context, id int, expected, state JobState) (bool, error)
	SetFailureNotifiedAt(ctx context.Context, id int, at time.Time) error
	IncrementAttemptCount(ctx context.Context, id int, now time.Time) error
	SetLLMData(ctx context.Context, id int, llmInput, llmOutput string, now time.Time) error
	// Heartbeat does nothing if the job is no longer processing.
	Heartbeat(ctx context.Context, id int, now time.Time) error

	// RequeueStaleJobs makes all processing jobs pending that haven't been updated since
	// staleBefore. It is one statement, so that a heartbeat can't come in between.
	RequeueStaleJobs(ctx context.Context, staleBefore, now time.Time) (int, error)
	// RequeueFailedJobs makes all failed jobs pending, except permanent failures and jobs
	// whose URL the same user has since extracted with another job, so that no duplicate
	// recipes are created. It is one statement, so that a manual retry can't come in between.
	RequeueFailedJobs(ctx context.Context, now time.Time) (int, error)

	// SaveFeedback replaces earlier feedback of the same user about the same job.
	SaveFeedback(ctx context.Context, feedback Feedback) error
	GetFeedback(ctx context.Context, jobID int) (Feedback, error)
	// ListFeedback returns the newest feedback first.
	ListFeedback(ctx context.Context, limit, offset int) ([]Feedback, error)
	CountFeedback(ctx context.Context) (int, error)
}

type JobFilter struct {
	// UserID is 0 for the jobs of all users.
	UserID int
}

// RecipeExtractor asks an LLM for the recipe in a source. All methods also return the prompt,
// even with an error, unless the LLM was not asked. They return ErrNoRecipe if the source has none.
type RecipeExtractor interface {
	FromWebsite(ctx context.Context, content string) (prompt string, recipe *ExtractedRecipe, err error)
	FromImage(ctx context.Context, image []byte) (prompt string, recipe *ExtractedRecipe, err error)
	FromTranscript(ctx context.Context, transcript string, about VideoContext) (prompt string, recipe *ExtractedRecipe, err error)
	FromAudio(ctx context.Context, mp3 []byte, about VideoContext) (prompt string, recipe *ExtractedRecipe, err error)
	// FromVideoLink works even if YouTube blocks requests from this server.
	FromVideoLink(ctx context.Context, videoID string, about VideoContext) (prompt string, recipe *ExtractedRecipe, err error)
}

// VideoContext is what is known about a video besides its content. Its description is empty if
// nothing is known.
type VideoContext struct {
	VideoMetadata
	LinkedPages []WebPage
}

type WebsiteFetcher interface {
	// Fetch may return an archived copy if the page itself is not available.
	Fetch(ctx context.Context, url string) (WebPage, error)
}

type WebPage struct {
	// URL differs from the requested one for archived copies.
	URL     string
	Content string
}

type VideoSource interface {
	Metadata(ctx context.Context, videoID string) (VideoMetadata, error)
	// Transcript returns ErrNoCaptions if the video has none. It prefers earlier languages.
	Transcript(ctx context.Context, videoID string, languages []string) (string, error)
	// Audio returns an MP3 file.
	Audio(ctx context.Context, videoID string) ([]byte, error)
}

type Notifier interface {
	ExtractionSucceeded(ctx context.Context, user accounts.User, recipeID int, recipeTitle string) error
	ExtractionFailed(ctx context.Context, user accounts.User, jobID int, errorMessage string) error
}

// UserFinder is implemented by accounts.Service.
type UserFinder interface {
	ActiveUser(ctx context.Context, userID int) (accounts.User, error)
}
