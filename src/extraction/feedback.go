package extraction

import (
	"slices"
	"strings"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

type FeedbackType string

const (
	FeedbackTypeGood        FeedbackType = "good"
	FeedbackTypeMissingInfo FeedbackType = "missing_info"
	FeedbackTypeInaccurate  FeedbackType = "inaccurate"
	FeedbackTypeOther       FeedbackType = "other"
)

var feedbackTypes = []FeedbackType{FeedbackTypeGood, FeedbackTypeMissingInfo, FeedbackTypeInaccurate, FeedbackTypeOther}

const (
	minRating = 1
	maxRating = 5
)

type Feedback struct {
	ID           int
	JobID        int
	UserID       int
	Username     string
	Rating       int
	FeedbackType FeedbackType
	Comment      *string
	CreatedAt    time.Time
}

// FeedbackDraft is feedback as a user enters it.
type FeedbackDraft struct {
	Rating  int
	Type    FeedbackType
	Comment string
}

func (d FeedbackDraft) validate() error {
	if d.Rating < minRating || d.Rating > maxRating {
		return domain.Invalid("Invalid rating")
	}
	if !slices.Contains(feedbackTypes, d.Type) {
		return domain.Invalid("Invalid feedback type")
	}
	return nil
}

func (d FeedbackDraft) toFeedback(jobID, userID int, now time.Time) Feedback {
	feedback := Feedback{JobID: jobID, UserID: userID, Rating: d.Rating, FeedbackType: d.Type, CreatedAt: now}
	if comment := strings.TrimSpace(d.Comment); comment != "" {
		feedback.Comment = &comment
	}
	return feedback
}
