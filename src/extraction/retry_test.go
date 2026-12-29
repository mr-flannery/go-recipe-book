package extraction

import (
	"errors"
	"fmt"
	"testing"
	"time"
)

func TestTechnicalRetryDelay_GrowsAndCapsPerJobType(t *testing.T) {
	cases := []struct {
		jobType JobType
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
		if got := NextDailyRetry(now).Format(time.RFC3339); got != c.want {
			t.Errorf("%s: expected %s, got %s", c.now, c.want, got)
		}
	}
}

func TestDecideFailure_DependsOnErrorAttemptAndJobType(t *testing.T) {
	technical := TechnicalErrorf("rate limited")
	other := errors.New("status 403")
	notifiedAt := testNow.Add(-time.Hour)

	tests := []struct {
		name          string
		job           Job
		err           error
		wantStatus    JobStatus
		wantRetryIn   time.Duration
		wantNotify    bool
		wantPermanent bool
	}{
		{"technical failure waits", Job{JobType: JobTypeWebsite}, technical, JobStatusPending, time.Minute, false, false},
		{"technical failure never gives up on websites", Job{JobType: JobTypeWebsite, AttemptCount: 100}, technical, JobStatusPending, time.Hour, false, false},
		{"video waits before its last attempt", Job{JobType: JobTypeVideo, AttemptCount: maxVideoAttempts - 2}, technical, JobStatusPending, 15 * time.Minute, false, false},
		{"video fails after its last attempt", Job{JobType: JobTypeVideo, AttemptCount: maxVideoAttempts - 1}, technical, JobStatusFailed, 0, true, false},
		{"other failure is retried at once", Job{JobType: JobTypeWebsite}, other, JobStatusPending, 0, false, false},
		{"other failure fails after the retry", Job{JobType: JobTypeWebsite, AttemptCount: maxAutoRetries}, other, JobStatusFailed, 0, true, false},
		{"missing recipe fails permanently", Job{JobType: JobTypeImage, AttemptCount: maxAutoRetries}, ErrNoRecipe, JobStatusFailed, 0, true, true},
		{"user is notified once", Job{JobType: JobTypeImage, AttemptCount: 5, JobState: JobState{FailureNotifiedAt: &notifiedAt}}, other, JobStatusFailed, 0, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := decideFailure(tt.job, tt.err, testNow)
			if got.State.Status != tt.wantStatus || got.RetryIn != tt.wantRetryIn || got.ShouldNotify != tt.wantNotify || got.State.FailedPermanently != tt.wantPermanent {
				t.Errorf("unexpected outcome: %+v", got)
			}
			if !got.State.UpdatedAt.Equal(testNow) {
				t.Errorf("expected the update time to be set, got %v", got.State.UpdatedAt)
			}
			if tt.wantRetryIn > 0 && !got.State.RetryAfter.Equal(testNow.Add(tt.wantRetryIn)) {
				t.Errorf("expected a retry in %v, got %v", tt.wantRetryIn, got.State.RetryAfter)
			}
			if keepsError := tt.wantRetryIn > 0 || tt.wantStatus == JobStatusFailed; keepsError != (got.State.ErrorMessage != nil) {
				t.Errorf("unexpected error message: %v", got.State.ErrorMessage)
			}
		})
	}
}

func TestIsPermanent_DistinguishesCauses(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"no recipe", fmt.Errorf("LLM extraction failed: %w", ErrNoRecipe), true},
		{"invalid JSON wrapped as technical", TechnicalErrorf("%w", ErrInvalidLLMResponse), true},
		{"video not found", ErrVideoNotFound, true},
		{"rate limit", TechnicalErrorf("video page returned status 429"), false},
		{"blocked website", errors.New("failed to fetch website x: status 403"), false},
	}
	for _, c := range cases {
		if got := IsPermanent(c.err); got != c.want {
			t.Errorf("%s: expected %v, got %v", c.name, c.want, got)
		}
	}
}
