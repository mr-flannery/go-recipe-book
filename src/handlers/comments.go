package handlers

import (
	"context"
	"net/http"

	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/i18n"
	"github.com/mr-flannery/go-recipe-book/src/logging"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

type CommentTemplateData struct {
	recipes.Comment
	Username string
	IsAuthor bool
}

func newCommentTemplateData(ctx context.Context, comment recipes.Comment, authorName string, isAuthor bool) CommentTemplateData {
	if comment.IsOrphaned() {
		authorName = i18n.T(ctx, "Deleted user")
	}
	return CommentTemplateData{Comment: comment, Username: authorName, IsAuthor: isAuthor}
}

func (h *Handler) CommentHTMXHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.Add(ctx, "action", "comment.create")
	user := auth.GetUserFromContext(ctx)
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	messages := errorMessages{failed: "Failed to save comment"}
	recipeID, err := parsePathID(r, "id", "Recipe ID")
	if err != nil {
		sendTextError(w, r, err, messages)
		return
	}
	logging.Add(ctx, "recipe.id", recipeID)

	comment, err := h.Recipes.AddComment(ctx, auth.ActorFromContext(ctx), recipeID, r.FormValue("comment"))
	if err != nil {
		sendTextError(w, r, err, messages)
		return
	}

	logging.Add(ctx, "comment.id", comment.ID)
	h.Renderer.RenderFragment(w, r, "comment.gohtml", newCommentTemplateData(ctx, comment, user.Username, true))
}

func (h *Handler) UpdateCommentHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.Add(ctx, "action", "comment.update")
	messages := errorMessages{
		notFound:  "Comment not found",
		forbidden: "Forbidden: You can only edit your own comments",
		failed:    "Failed to update comment",
	}
	commentID, err := parsePathID(r, "id", "Comment ID")
	if err != nil {
		sendTextError(w, r, err, messages)
		return
	}
	user := auth.GetUserFromContext(ctx)
	if user == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	logging.Add(ctx, "comment.id", commentID)

	comment, err := h.Recipes.UpdateComment(ctx, auth.ActorFromContext(ctx), commentID, r.FormValue("comment"))
	if err != nil {
		sendTextError(w, r, err, messages)
		return
	}
	h.Renderer.RenderFragment(w, r, "comment.gohtml", newCommentTemplateData(ctx, comment, user.Username, true))
}

func (h *Handler) DeleteCommentHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.Add(ctx, "action", "comment.delete")
	messages := errorMessages{
		notFound:  "Comment not found",
		forbidden: "Forbidden: You can only delete your own comments",
		failed:    "Failed to delete comment",
	}
	commentID, err := parsePathID(r, "id", "Comment ID")
	if err != nil {
		sendTextError(w, r, err, messages)
		return
	}
	if auth.GetUserFromContext(ctx) == nil {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	logging.Add(ctx, "comment.id", commentID)

	if err := h.Recipes.DeleteComment(ctx, auth.ActorFromContext(ctx), commentID); err != nil {
		sendTextError(w, r, err, messages)
		return
	}
	w.WriteHeader(http.StatusOK)
}
