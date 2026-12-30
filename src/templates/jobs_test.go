package templates_test

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/extraction"
	"github.com/mr-flannery/go-recipe-book/src/handlers"
	"github.com/mr-flannery/go-recipe-book/src/templates"
)

func TestJobPages_OfferRetryAndFeedbackAccordingToState(t *testing.T) {
	now := time.Now()
	later := now.Add(time.Hour)
	tests := []struct {
		name           string
		state          extraction.JobState
		wantRetry      bool
		wantAdminRetry bool
		wantFeedback   bool
		wantUpdates    bool
	}{
		{"pending", extraction.JobState{Status: extraction.JobStatusPending, UpdatedAt: now}, false, false, false, true},
		{"waiting", extraction.JobState{Status: extraction.JobStatusPending, UpdatedAt: now, RetryAfter: &later}, true, false, false, true},
		{"running", extraction.JobState{Status: extraction.JobStatusProcessing, UpdatedAt: now}, false, false, false, true},
		{"stuck", extraction.JobState{Status: extraction.JobStatusProcessing, UpdatedAt: now.Add(-time.Hour)}, true, true, false, true},
		{"failed", extraction.JobState{Status: extraction.JobStatusFailed, UpdatedAt: now}, true, true, false, false},
		{"completed", extraction.JobState{Status: extraction.JobStatusCompleted, UpdatedAt: now}, false, false, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			job := extraction.Job{ID: 7, JobType: extraction.JobTypeWebsite, JobState: tt.state}
			user := &auth.UserInfo{IsLoggedIn: true, IsAdmin: true, UserID: 1}
			list := handlers.JobsListData{UserInfo: user, Jobs: []extraction.Job{job}, ListPage: handlers.ListPage{Page: 1, TotalPages: 1, TotalCount: 1}}

			detail := render(t, "account-job-detail.gohtml", handlers.JobDetailData{UserInfo: user, Job: job})
			for what, check := range map[string]struct {
				page   string
				marker string
				want   bool
			}{
				"retry on detail page": {detail, `action="/account/jobs/7/retry"`, tt.wantRetry},
				"feedback form":        {detail, `action="/account/jobs/7/feedback"`, tt.wantFeedback},
				"live updates":         {detail, "new EventSource", tt.wantUpdates},
				"retry in own list":    {render(t, "account-jobs.gohtml", list), `action="/account/jobs/7/retry"`, tt.wantRetry},
				"retry in admin list":  {render(t, "admin-jobs.gohtml", list), `action="/account/jobs/7/retry"`, tt.wantAdminRetry},
			} {
				if got := strings.Contains(check.page, check.marker); got != check.want {
					t.Errorf("%s: got %v, want %v", what, got, check.want)
				}
			}
		})
	}
}

func render(t *testing.T, name string, data any) string {
	t.Helper()
	var page bytes.Buffer
	if err := templates.NewRenderer(templates.Templates).Render(context.Background(), &page, name, data); err != nil {
		t.Fatalf("failed to render %s: %v", name, err)
	}
	return page.String()
}
