package extraction

import (
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

var testNow = time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC)

func TestJobState_AllowsRetryOnlyWhenFailedStuckOrWaiting(t *testing.T) {
	later, earlier := testNow.Add(time.Minute), testNow.Add(-time.Minute)
	tests := []struct {
		name        string
		status      JobStatus
		silentFor   time.Duration
		retryAfter  *time.Time
		isStuck     bool
		isWaiting   bool
		isRetryable bool
	}{
		{"failed", JobStatusFailed, time.Hour, nil, false, false, true},
		{"completed", JobStatusCompleted, time.Hour, nil, false, false, false},
		{"pending", JobStatusPending, time.Hour, nil, false, false, false},
		{"pending and due", JobStatusPending, 0, &earlier, false, false, false},
		{"pending and due right now", JobStatusPending, 0, &testNow, false, false, false},
		{"waiting for retry", JobStatusPending, 0, &later, false, true, true},
		{"running", JobStatusProcessing, StaleJobThreshold, nil, false, false, false},
		{"running after a scheduled retry", JobStatusProcessing, 0, &later, false, false, false},
		{"stuck", JobStatusProcessing, StaleJobThreshold + time.Second, nil, true, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			state := JobState{Status: tt.status, UpdatedAt: testNow.Add(-tt.silentFor), RetryAfter: tt.retryAfter}
			if got := state.IsStuck(testNow); got != tt.isStuck {
				t.Errorf("IsStuck = %v, want %v", got, tt.isStuck)
			}
			if got := state.IsWaitingForRetry(testNow); got != tt.isWaiting {
				t.Errorf("IsWaitingForRetry = %v, want %v", got, tt.isWaiting)
			}
			if got := state.CanRetry(testNow); got != tt.isRetryable {
				t.Errorf("CanRetry = %v, want %v", got, tt.isRetryable)
			}
		})
	}
}

func TestJobCanBeAccessedBy_AllowsOnlyOwnerAndAdmins(t *testing.T) {
	job := Job{UserID: 1}
	for actor, want := range map[domain.Actor]bool{
		{UserID: 1}:                true,
		{UserID: 2, IsAdmin: true}: true,
		{UserID: 2}:                false,
		{}:                         false,
	} {
		if got := job.CanBeAccessedBy(actor); got != want {
			t.Errorf("%+v: got %v, want %v", actor, got, want)
		}
	}
}

func TestParseVideoID_AcceptsOnlyYouTubeURLs(t *testing.T) {
	for url, want := range map[string]string{
		"https://www.youtube.com/watch?v=dQw4w9WgXcQ":                    "dQw4w9WgXcQ",
		"youtube.com/watch?v=dQw4w9WgXcQ&t=10":                           "dQw4w9WgXcQ",
		"https://youtu.be/dQw4w9WgXcQ?si=x":                              "dQw4w9WgXcQ",
		"https://www.youtube.com/embed/dQw4w9WgXcQ":                      "dQw4w9WgXcQ",
		"https://www.youtube.com/watch?list=PL123&v=dQw4w9WgXcQ&index=2": "dQw4w9WgXcQ",
		"https://WWW.YouTube.com/watch?v=dQw4w9WgXcQ":                    "dQw4w9WgXcQ",
		"https://www.youtube.com/watch/?v=dQw4w9WgXcQ":                   "dQw4w9WgXcQ",
		"https://m.youtube.com/watch?v=dQw4w9WgXcQ#t=10":                 "dQw4w9WgXcQ",
		"https://music.youtube.com/watch?v=dQw4w9WgXcQ":                  "dQw4w9WgXcQ",
		"https://www.youtube.com/shorts/dQw4w9WgXcQ?feature=share":       "dQw4w9WgXcQ",
		"https://www.youtube.com/live/dQw4w9WgXcQ":                       "dQw4w9WgXcQ",
		"https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ":             "dQw4w9WgXcQ",
		"http://youtu.be/dQw4w9WgXcQ&feature=share":                      "dQw4w9WgXcQ",
		"--exec=evil youtube.com/watch?v=dQw4w9WgXcQ":                    "",
		"https://example.com/?u=youtube.com/watch?v=dQw4w9WgXcQ":         "",
		"https://youtube.com.example.com/watch?v=dQw4w9WgXcQ":            "",
		"https://www.youtube.com/watch?v=dQw4w9WgXcQtoolong":             "",
		"https://www.youtube.com/watch?list=PL123":                       "",
		"ftp://youtube.com/watch?v=dQw4w9WgXcQ":                          "",
		"":                                                               "",
		"dQw4w9WgXcQ":                                                    "",
		"https://example.com/watch?v=dQw4w9WgXcQ":                        "",
		"https://www.youtube.com/watch?v=short":                          "",
		"https://www.youtube.com/channel/UC1234567890abcd":               "",
	} {
		got, err := ParseVideoID(url)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("ParseVideoID(%q) = %q, %v, want %q", url, got, err, want)
		}
	}
}
