package handlers

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/extraction"
	"github.com/mr-flannery/go-recipe-book/src/i18n"
	"github.com/mr-flannery/go-recipe-book/src/logging"
)

type ExtractPageData struct {
	UserInfo *auth.UserInfo
	Error    string
	Success  string
}

func (h *Handler) GetExtractHandler(w http.ResponseWriter, r *http.Request) {
	userInfo := auth.GetUserInfoFromContext(r.Context())
	data := ExtractPageData{
		UserInfo: userInfo,
		Error:    r.URL.Query().Get("error"),
		Success:  r.URL.Query().Get("success"),
	}
	h.Renderer.RenderPage(w, r, "extract.gohtml", data)
}

func (h *Handler) PostExtractWebsiteHandler(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		redirectWithError(w, r, "/extract", i18n.T(r.Context(), "Invalid form data"))
		return
	}

	jobID, err := h.Extraction.SubmitWebsite(r.Context(), auth.ActorFromContext(r.Context()), r.FormValue("url"))
	h.redirectToSubmittedJob(w, r, extraction.JobTypeWebsite, jobID, err)
}

func (h *Handler) PostExtractVideoHandler(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		redirectWithError(w, r, "/extract", i18n.T(r.Context(), "Invalid form data"))
		return
	}

	jobID, err := h.Extraction.SubmitVideo(r.Context(), auth.ActorFromContext(r.Context()), r.FormValue("url"))
	h.redirectToSubmittedJob(w, r, extraction.JobTypeVideo, jobID, err)
}

func (h *Handler) PostExtractImageHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	if err := r.ParseMultipartForm(extraction.MaxImageSize); err != nil {
		redirectWithError(w, r, "/extract", i18n.T(ctx, extraction.ErrImageTooLarge.Error()))
		return
	}

	file, header, err := r.FormFile("image")
	if err != nil {
		redirectWithError(w, r, "/extract", i18n.T(r.Context(), "Please select an image file"))
		return
	}
	defer file.Close()

	// One byte more than allowed is enough for the service to reject the image.
	image, err := io.ReadAll(io.LimitReader(file, extraction.MaxImageSize+1))
	if err != nil {
		redirectWithError(w, r, "/extract", i18n.T(r.Context(), "Failed to read image"))
		return
	}

	logging.Add(ctx, "image_size", len(image))
	jobID, err := h.Extraction.SubmitImage(ctx, auth.ActorFromContext(ctx), header.Header.Get("Content-Type"), image)
	h.redirectToSubmittedJob(w, r, extraction.JobTypeImage, jobID, err)
}

func (h *Handler) redirectToSubmittedJob(w http.ResponseWriter, r *http.Request, jobType extraction.JobType, jobID int, err error) {
	ctx := r.Context()
	if err != nil {
		redirectWithFailure(w, r, "/extract", err, errorMessages{failed: "Failed to create extraction job"})
		return
	}

	logging.AddMany(ctx, map[string]any{
		"action":   "extraction.submit",
		"job_id":   jobID,
		"job_type": string(jobType),
	})
	http.Redirect(w, r, jobPath(jobID), http.StatusSeeOther)
}

const jobsPath = "/account/jobs"

func jobPath(jobID int) string {
	return jobsPath + "/" + strconv.Itoa(jobID)
}

type JobsListData struct {
	UserInfo *auth.UserInfo
	Jobs     []extraction.Job
	ListPage
}

func (h *Handler) GetAccountJobsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	page := pageFromQuery(r)
	const pageSize = 20

	jobs, err := h.Extraction.ListForUser(ctx, auth.ActorFromContext(ctx), page, pageSize)
	logging.AddError(ctx, err, "Failed to fetch jobs")

	h.Renderer.RenderPage(w, r, "account-jobs.gohtml", JobsListData{
		UserInfo: auth.GetUserInfoFromContext(ctx),
		Jobs:     jobs.Jobs,
		ListPage: newListPage(page, pageSize, jobs.Total),
	})
}

type JobDetailData struct {
	UserInfo *auth.UserInfo
	Job      extraction.Job
	Feedback *extraction.Feedback
	Error    string
	Success  string
}

func (h *Handler) GetAccountJobDetailHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	jobID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		h.Renderer.RenderError(w, r, http.StatusBadRequest, i18n.T(r.Context(), "Invalid job ID"))
		return
	}

	job, err := h.Extraction.Get(ctx, auth.ActorFromContext(ctx), jobID)
	if err != nil {
		h.renderErrorPage(w, r, err, jobErrors)
		return
	}

	h.Renderer.RenderPage(w, r, "account-job-detail.gohtml", JobDetailData{
		UserInfo: auth.GetUserInfoFromContext(ctx),
		Job:      job,
		Feedback: h.getJobFeedback(ctx, jobID),
		Error:    r.URL.Query().Get("error"),
		Success:  r.URL.Query().Get("success"),
	})
}

var jobErrors = errorMessages{notFound: "Job not found", forbidden: "Access denied", failed: "Failed to load job"}

// getJobFeedback returns nil if there is no feedback or it could not be loaded.
func (h *Handler) getJobFeedback(ctx context.Context, jobID int) *extraction.Feedback {
	feedback, err := h.Extraction.GetFeedback(ctx, auth.ActorFromContext(ctx), jobID)
	if err != nil {
		if !errors.Is(err, domain.ErrNotFound) {
			logging.AddError(ctx, err, "Failed to fetch feedback")
		}
		return nil
	}
	return &feedback
}

func (h *Handler) PostJobFeedbackHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	jobID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.Redirect(w, r, jobsPath, http.StatusSeeOther)
		return
	}
	if err := r.ParseForm(); err != nil {
		redirectWithError(w, r, jobPath(jobID), i18n.T(r.Context(), "Invalid form data"))
		return
	}

	// The domain rejects 0, which a rating that isn't a number turns into.
	rating, _ := strconv.Atoi(r.FormValue("rating"))
	draft := extraction.FeedbackDraft{
		Rating:  rating,
		Type:    extraction.FeedbackType(r.FormValue("feedback_type")),
		Comment: r.FormValue("comment"),
	}
	if err := h.Extraction.GiveFeedback(ctx, auth.ActorFromContext(ctx), jobID, draft); err != nil {
		redirectAfterFailedJobChange(w, r, jobID, err, errorMessages{failed: "Failed to save feedback"})
		return
	}

	logging.AddMany(ctx, map[string]any{
		"action":        "extraction.feedback",
		"job_id":        jobID,
		"rating":        draft.Rating,
		"feedback_type": string(draft.Type),
	})
	http.Redirect(w, r, jobPath(jobID)+"?success="+i18n.T(ctx, "Feedback submitted"), http.StatusSeeOther)
}

func (h *Handler) PostJobRetryHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	jobID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.Redirect(w, r, jobsPath, http.StatusSeeOther)
		return
	}

	if err := h.Extraction.Retry(ctx, auth.ActorFromContext(ctx), jobID); err != nil {
		redirectAfterFailedJobChange(w, r, jobID, err, errorMessages{failed: "Failed to retry job"})
		return
	}

	logging.AddMany(ctx, map[string]any{
		"action": "extraction.retry",
		"job_id": jobID,
	})
	http.Redirect(w, r, jobPath(jobID)+"?success="+i18n.T(ctx, "Job queued for retry"), http.StatusSeeOther)
}

func redirectAfterFailedJobChange(w http.ResponseWriter, r *http.Request, jobID int, err error, messages errorMessages) {
	statusCode, message := messages.resolve(r.Context(), err)
	if statusCode == http.StatusNotFound || statusCode == http.StatusForbidden {
		http.Redirect(w, r, jobsPath, http.StatusSeeOther)
		return
	}
	redirectWithError(w, r, jobPath(jobID), message)
}

func (h *Handler) GetAdminJobsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	page := pageFromQuery(r)
	const pageSize = 50

	jobs, err := h.Extraction.ListAll(ctx, auth.ActorFromContext(ctx), page, pageSize)
	logging.AddError(ctx, err, "Failed to fetch jobs")

	h.Renderer.RenderPage(w, r, "admin-jobs.gohtml", JobsListData{
		UserInfo: auth.GetUserInfoFromContext(ctx),
		Jobs:     jobs.Jobs,
		ListPage: newListPage(page, pageSize, jobs.Total),
	})
}

type AdminFeedbackData struct {
	UserInfo *auth.UserInfo
	Feedback []extraction.Feedback
	ListPage
}

func (h *Handler) GetAdminFeedbackHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	page := pageFromQuery(r)
	const pageSize = 50

	feedback, err := h.Extraction.ListFeedback(ctx, auth.ActorFromContext(ctx), page, pageSize)
	logging.AddError(ctx, err, "Failed to fetch feedback")

	h.Renderer.RenderPage(w, r, "admin-feedback.gohtml", AdminFeedbackData{
		UserInfo: auth.GetUserInfoFromContext(ctx),
		Feedback: feedback.Feedback,
		ListPage: newListPage(page, pageSize, feedback.Total),
	})
}
