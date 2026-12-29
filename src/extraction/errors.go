package extraction

import (
	"errors"
	"fmt"
	"slices"
)

var (
	ErrNoCaptions = errors.New("this video does not have captions/subtitles available")

	ErrInvalidVideoURL = errors.New("invalid YouTube URL")
	// ErrVideoNotFound must only be returned if it is certain that the video can't be accessed.
	ErrVideoNotFound   = errors.New("video was deleted, is private or does not exist")
	ErrInvalidURL      = errors.New("invalid URL")
	ErrBlockedAddress  = errors.New("this address is not publicly reachable")
	ErrPageNotFound    = errors.New("page not found")
	ErrNotHTML         = errors.New("not an HTML page")
	ErrContentTooLarge = errors.New("content too large")

	ErrNoRecipe           = errors.New("no recipe found in the source")
	ErrInvalidLLMResponse = errors.New("failed to parse recipe JSON")

	// errPanicked is shown to the user. The cause is only logged.
	errPanicked = errors.New("an unexpected internal error occurred")
)

// Retrying these can't succeed, or would pay for another LLM answer about the
// same content. Everything else is retried daily.
var permanentErrors = []error{
	ErrInvalidVideoURL,
	ErrVideoNotFound,
	ErrInvalidURL,
	ErrBlockedAddress,
	ErrPageNotFound,
	ErrNotHTML,
	ErrContentTooLarge,
	ErrNoRecipe,
	ErrInvalidLLMResponse,
	errPanicked,
}

func IsPermanent(err error) bool {
	return slices.ContainsFunc(permanentErrors, func(permanent error) bool {
		return errors.Is(err, permanent)
	})
}

// technicalError wraps errors that are caused by transient infrastructure
// issues (e.g. model unavailable, API down). Jobs that fail with one are
// automatically rescheduled rather than permanently failed.
type technicalError struct {
	cause error
}

func (e *technicalError) Error() string { return e.cause.Error() }
func (e *technicalError) Unwrap() error { return e.cause }

// TechnicalErrorf formats like fmt.Errorf.
func TechnicalErrorf(format string, args ...any) error {
	return &technicalError{cause: fmt.Errorf(format, args...)}
}

func IsTechnical(err error) bool {
	var technical *technicalError
	return errors.As(err, &technical)
}
