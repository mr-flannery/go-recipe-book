package extraction

import "time"

const maxAutoRetries = 1

const (
	// After the first attempt and this many retries, video jobs stop relying on
	// captions and audio, and send the video link to the LLM instead.
	videoSourceRetries = 5
	// Every video link attempt can cost several cents, so these are capped.
	maxVideoLinkAttempts = 3
	maxVideoAttempts     = 1 + videoSourceRetries + maxVideoLinkAttempts
)

// Transient failures (rate limits, upstream outages) usually clear within
// minutes, so retry quickly at first and back off to hourly.
var technicalRetryDelays = []time.Duration{
	1 * time.Minute,
	5 * time.Minute,
	15 * time.Minute,
	1 * time.Hour,
}

// Shorter than technicalRetryDelays, because video jobs have the video link to
// fall back on once these retries are used up.
var videoRetryDelays = []time.Duration{
	1 * time.Minute,
	2 * time.Minute,
	5 * time.Minute,
	10 * time.Minute,
	15 * time.Minute,
}

func technicalRetryDelay(jobType JobType, attempt int) time.Duration {
	delays := technicalRetryDelays
	if jobType == JobTypeVideo {
		delays = videoRetryDelays
	}
	return delays[min(max(attempt-1, 0), len(delays)-1)]
}

const dailyRetryHourUTC = 4

// NextDailyRetry returns when failed jobs are requeued next.
func NextDailyRetry(now time.Time) time.Time {
	now = now.UTC()
	next := time.Date(now.Year(), now.Month(), now.Day(), dailyRetryHourUTC, 0, 0, 0, time.UTC)
	if !next.After(now) {
		next = next.AddDate(0, 0, 1)
	}
	return next
}

// FailureOutcome says what happens to a job after a failed attempt.
type FailureOutcome struct {
	State JobState
	// RetryIn is only set if the next attempt has to wait.
	RetryIn time.Duration
	// ShouldNotify is false if the user already knows, because the job failed before.
	ShouldNotify bool
}

func decideFailure(job Job, err error, now time.Time) FailureOutcome {
	attempt := job.AttemptCount + 1

	areVideoAttemptsExhausted := job.JobType == JobTypeVideo && attempt >= maxVideoAttempts
	if IsTechnical(err) && !areVideoAttemptsExhausted {
		delay := technicalRetryDelay(job.JobType, attempt)
		return FailureOutcome{State: job.scheduledForRetry(now.Add(delay), err.Error(), now), RetryIn: delay}
	}

	if attempt <= maxAutoRetries {
		return FailureOutcome{State: job.retried(now)}
	}

	return FailureOutcome{
		State:        job.failed(err.Error(), IsPermanent(err), now),
		ShouldNotify: job.FailureNotifiedAt == nil,
	}
}
