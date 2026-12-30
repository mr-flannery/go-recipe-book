package templates

import (
	"context"
	"html/template"
	"io"
	"net/http"

	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/domain"
	"github.com/mr-flannery/go-recipe-book/src/i18n"
)

// Renderer renders in the language of the request. Messages must already be translated.
type Renderer interface {
	Render(ctx context.Context, w io.Writer, name string, data any) error
	RenderPage(w http.ResponseWriter, r *http.Request, name string, data any)
	RenderFragment(w http.ResponseWriter, r *http.Request, name string, data any)
	RenderError(w http.ResponseWriter, r *http.Request, statusCode int, message string)
}

type renderer struct {
	templates map[domain.Language]*template.Template
}

func NewRenderer(templates map[domain.Language]*template.Template) Renderer {
	return &renderer{
		templates: templates,
	}
}

func (r *renderer) Render(ctx context.Context, w io.Writer, name string, data any) error {
	return r.templates[i18n.FromContext(ctx)].ExecuteTemplate(w, name, data)
}

func (r *renderer) RenderPage(w http.ResponseWriter, req *http.Request, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := r.Render(req.Context(), w, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (r *renderer) RenderFragment(w http.ResponseWriter, req *http.Request, name string, data any) {
	w.Header().Set("Content-Type", "text/html")
	if err := r.Render(req.Context(), w, name, data); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

type ErrorPageData struct {
	StatusCode int
	Title      string
	Message    string
	UserInfo   *auth.UserInfo
}

func statusTitle(ctx context.Context, code int) string {
	switch code {
	case http.StatusBadRequest:
		return i18n.T(ctx, "Bad Request")
	case http.StatusUnauthorized:
		return i18n.T(ctx, "Unauthorized")
	case http.StatusForbidden:
		return i18n.T(ctx, "Access Denied")
	case http.StatusNotFound:
		return i18n.T(ctx, "Not Found")
	case http.StatusTooManyRequests:
		return i18n.T(ctx, "Too Many Requests")
	case http.StatusInternalServerError:
		return i18n.T(ctx, "Something Went Wrong")
	default:
		return i18n.T(ctx, "Error")
	}
}

func (r *renderer) RenderError(w http.ResponseWriter, req *http.Request, statusCode int, message string) {
	data := ErrorPageData{
		StatusCode: statusCode,
		Title:      statusTitle(req.Context(), statusCode),
		Message:    message,
		UserInfo:   auth.GetUserInfoFromContext(req.Context()),
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(statusCode)
	if err := r.Render(req.Context(), w, "error.gohtml", data); err != nil {
		http.Error(w, message, statusCode)
	}
}
