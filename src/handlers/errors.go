package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/i18n"
	"github.com/mr-flannery/go-recipe-book/src/logging"
)

// errorMessages holds what a handler tells the user when a use case fails.
// The domain itself describes what is wrong with invalid input, and sometimes why something
// is forbidden.
type errorMessages struct {
	notFound  string
	forbidden string
	failed    string
}

// resolve is the only place that maps domain errors to status codes. It also logs the error and
// translates the message.
func (m errorMessages) resolve(ctx context.Context, err error) (statusCode int, message string) {
	var invalid *domain.InvalidError
	var forbidden *domain.ForbiddenError
	var lookup *domain.LookupError
	switch {
	case errors.As(err, &invalid):
		statusCode, message = http.StatusBadRequest, invalid.Message
	case errors.Is(err, domain.ErrNotFound):
		statusCode, message = http.StatusNotFound, m.notFound
	// m.failed may be about a later step of the use case.
	case errors.As(err, &lookup):
		statusCode, message = http.StatusInternalServerError, auth.FailureMessage
	case errors.As(err, &forbidden):
		statusCode, message = http.StatusForbidden, forbidden.Message
	case errors.Is(err, domain.ErrForbidden):
		statusCode, message = http.StatusForbidden, m.forbidden
	default:
		statusCode, message = http.StatusInternalServerError, m.failed
	}
	logging.AddError(ctx, err, message)
	return statusCode, i18n.T(ctx, message)
}

// rejectAnonymous answers the request and returns true if nobody is logged in. It is a second
// check in case a route lacks auth.RequireAuth.
func (h *Handler) rejectAnonymous(w http.ResponseWriter, r *http.Request) bool {
	if !auth.ActorFromContext(r.Context()).IsAnonymous() {
		return false
	}
	h.Renderer.RenderError(w, r, http.StatusUnauthorized, i18n.T(r.Context(), "You must be logged in to do this."))
	return true
}

func (h *Handler) renderErrorPage(w http.ResponseWriter, r *http.Request, err error, messages errorMessages) {
	statusCode, message := messages.resolve(r.Context(), err)
	h.Renderer.RenderError(w, r, statusCode, message)
}

// sendTextError answers requests that scripts make, like those of htmx.
func sendTextError(w http.ResponseWriter, r *http.Request, err error, messages errorMessages) {
	statusCode, message := messages.resolve(r.Context(), err)
	http.Error(w, message, statusCode)
}

func sendJSONFailure(w http.ResponseWriter, r *http.Request, err error, messages errorMessages) {
	statusCode, message := messages.resolve(r.Context(), err)
	sendJSONError(w, message, statusCode)
}

type APIErrorResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error"`
}

func sendJSONError(w http.ResponseWriter, message string, statusCode int) {
	sendJSON(w, statusCode, APIErrorResponse{Success: false, Error: message})
}

func sendJSON(w http.ResponseWriter, statusCode int, response any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(response)
}

// parsePathID returns a domain.InvalidError if the ID is missing or not a number. The label
// names the ID in the message and starts with an uppercase letter.
func parsePathID(r *http.Request, key, label string) (int, error) {
	value := r.PathValue(key)
	if value == "" {
		return 0, domain.Invalid(label + " is required")
	}
	id, err := strconv.Atoi(value)
	if err != nil {
		return 0, domain.Invalid("Invalid " + strings.ToLower(label[:1]) + label[1:])
	}
	return id, nil
}

// redirectWithFailure shows on the page that the path leads to why a use case failed.
func redirectWithFailure(w http.ResponseWriter, r *http.Request, path string, err error, messages errorMessages) {
	_, message := messages.resolve(r.Context(), err)
	redirectWithError(w, r, path, message)
}

// redirectWithError shows the message on the page that the path leads to.
func redirectWithError(w http.ResponseWriter, r *http.Request, path, message string) {
	http.Redirect(w, r, path+"?error="+message, http.StatusSeeOther)
}
