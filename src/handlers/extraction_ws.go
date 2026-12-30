package handlers

import (
	"bytes"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/extraction"
	"github.com/mr-flannery/go-recipe-book/src/logging"
)

type jobStatusFragment struct {
	Job      extraction.Job
	Feedback *extraction.Feedback
}

// GetJobStatusSSEHandler streams job status updates to the client via
// Server-Sent Events. It sends an event whenever the status changes and
// closes the stream once the job reaches a terminal state.
func (h *Handler) GetJobStatusSSEHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	actor := auth.ActorFromContext(ctx)

	jobID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.Error(w, "Invalid job ID", http.StatusBadRequest)
		return
	}

	job, err := h.Extraction.Get(ctx, actor, jobID)
	if err != nil {
		sendTextError(w, r, err, jobErrors)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no") // disable nginx buffering
	w.WriteHeader(http.StatusOK)

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming not supported", http.StatusInternalServerError)
		return
	}

	logging.AddMany(ctx, map[string]any{
		"action": "job.sse.connect",
		"job_id": jobID,
	})

	sendFragment := func(current *jobStatusFragment) error {
		var buf bytes.Buffer
		if err := h.Renderer.Render(ctx, &buf, "job-status-fragment", current); err != nil {
			return err
		}
		// SSE format: each line of data prefixed with "data: ", terminated by two newlines.
		for _, line := range bytes.Split(buf.Bytes(), []byte("\n")) {
			if _, err := fmt.Fprintf(w, "data: %s\n", line); err != nil {
				return err
			}
		}
		_, err := fmt.Fprint(w, "\n")
		flusher.Flush()
		return err
	}

	jobStateKey := func(j extraction.Job) string {
		key := fmt.Sprintf("%s/%d", j.Status, j.AttemptCount)
		if j.RetryAfter != nil {
			key += "/" + j.RetryAfter.String()
		}
		return key
	}

	lastState := jobStateKey(job)
	if err := sendFragment(&jobStatusFragment{Job: job, Feedback: h.getJobFeedback(ctx, jobID)}); err != nil {
		slog.Debug("SSE: initial write failed", "job_id", jobID, "error", err)
		return
	}

	if job.IsTerminal() {
		return
	}

	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			logging.AddMany(ctx, map[string]any{
				"action": "job.sse.disconnect",
				"job_id": jobID,
			})
			return

		case <-h.ShuttingDown:
			return

		case <-ticker.C:
			latest, err := h.Extraction.Get(ctx, actor, jobID)
			if err != nil {
				slog.Warn("SSE: failed to fetch job", "job_id", jobID, "error", err)
				continue
			}

			if state := jobStateKey(latest); state != lastState {
				lastState = state
				if err := sendFragment(&jobStatusFragment{Job: latest, Feedback: h.getJobFeedback(ctx, jobID)}); err != nil {
					slog.Debug("SSE: write failed", "job_id", jobID, "error", err)
					return
				}
				logging.AddMany(ctx, map[string]any{
					"action":     "job.sse.update",
					"job_id":     jobID,
					"new_status": string(latest.Status),
				})
			}

			if latest.IsTerminal() {
				return
			}
		}
	}
}
