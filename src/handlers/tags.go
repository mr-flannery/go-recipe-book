package handlers

import (
	"net/http"

	"github.com/mr-flannery/go-recipe-book/src/auth"
	"github.com/mr-flannery/go-recipe-book/src/logging"
)

type TagSearchResponse struct {
	Tags []string `json:"tags"`
}

type TagResponse struct {
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
}

func (h *Handler) SearchTagsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.Add(ctx, "action", "tag.search")

	tags, err := h.Recipes.SearchTags(ctx, r.URL.Query().Get("q"))
	if err != nil {
		sendJSONFailure(w, r, err, errorMessages{failed: "Failed to search tags"})
		return
	}
	tagNames := make([]string, len(tags))
	for i, tag := range tags {
		tagNames[i] = tag.Name
	}
	logging.Add(ctx, "result.count", len(tagNames))
	sendJSON(w, http.StatusOK, TagSearchResponse{Tags: tagNames})
}

func (h *Handler) SearchUserTagsHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.Add(ctx, "action", "user_tag.search")
	if auth.GetUserFromContext(ctx) == nil {
		sendJSONError(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	tagNames, err := h.Recipes.SearchUserTags(ctx, auth.ActorFromContext(ctx), r.URL.Query().Get("q"))
	if err != nil {
		sendJSONFailure(w, r, err, errorMessages{failed: "Failed to search user tags"})
		return
	}
	logging.Add(ctx, "result.count", len(tagNames))
	sendJSON(w, http.StatusOK, TagSearchResponse{Tags: tagNames})
}

func parseTagName(r *http.Request) string {
	if err := r.ParseMultipartForm(1024); err != nil {
		r.ParseForm()
	}
	return r.FormValue("tag")
}

func (h *Handler) AddTagToRecipeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.Add(ctx, "action", "tag.add")
	messages := errorMessages{
		notFound:  "Recipe not found",
		forbidden: "Only the recipe author can add tags",
		failed:    "Failed to add tag to recipe",
	}
	recipeID, err := parsePathID(r, "id", "Recipe ID")
	if err != nil {
		sendJSONFailure(w, r, err, messages)
		return
	}
	if auth.GetUserFromContext(ctx) == nil {
		sendJSONError(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	tagName := parseTagName(r)
	logging.AddMany(ctx, map[string]any{"recipe.id": recipeID, "tag.name": tagName})
	tag, err := h.Recipes.AddTag(ctx, auth.ActorFromContext(ctx), recipeID, tagName)
	if err != nil {
		sendJSONFailure(w, r, err, messages)
		return
	}
	logging.Add(ctx, "tag.id", tag.ID)
	sendJSON(w, http.StatusOK, TagResponse{Success: true})
}

func (h *Handler) RemoveTagFromRecipeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.Add(ctx, "action", "tag.remove")
	messages := errorMessages{
		notFound:  "Recipe not found",
		forbidden: "Only the recipe author can remove tags",
		failed:    "Failed to remove tag from recipe",
	}
	recipeID, err := parsePathID(r, "id", "Recipe ID")
	if err != nil {
		sendJSONFailure(w, r, err, messages)
		return
	}
	tagID, err := parsePathID(r, "tagId", "Tag ID")
	if err != nil {
		sendJSONFailure(w, r, err, messages)
		return
	}
	if auth.GetUserFromContext(ctx) == nil {
		sendJSONError(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	logging.AddMany(ctx, map[string]any{"recipe.id": recipeID, "tag.id": tagID})
	if err := h.Recipes.RemoveTag(ctx, auth.ActorFromContext(ctx), recipeID, tagID); err != nil {
		sendJSONFailure(w, r, err, messages)
		return
	}
	sendJSON(w, http.StatusOK, TagResponse{Success: true})
}

func (h *Handler) AddUserTagToRecipeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.Add(ctx, "action", "user_tag.add")
	messages := errorMessages{notFound: "Recipe not found", failed: "Failed to add user tag"}
	recipeID, err := parsePathID(r, "id", "Recipe ID")
	if err != nil {
		sendJSONFailure(w, r, err, messages)
		return
	}
	if auth.GetUserFromContext(ctx) == nil {
		sendJSONError(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	tagName := parseTagName(r)
	logging.AddMany(ctx, map[string]any{"recipe.id": recipeID, "user_tag.name": tagName})
	if err := h.Recipes.AddUserTag(ctx, auth.ActorFromContext(ctx), recipeID, tagName); err != nil {
		sendJSONFailure(w, r, err, messages)
		return
	}
	sendJSON(w, http.StatusOK, TagResponse{Success: true})
}

func (h *Handler) RemoveUserTagHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.Add(ctx, "action", "user_tag.remove")
	messages := errorMessages{failed: "Failed to remove user tag"}
	tagID, err := parsePathID(r, "tagId", "Tag ID")
	if err != nil {
		sendJSONFailure(w, r, err, messages)
		return
	}
	if auth.GetUserFromContext(ctx) == nil {
		sendJSONError(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	logging.Add(ctx, "user_tag.id", tagID)
	if err := h.Recipes.RemoveUserTag(ctx, auth.ActorFromContext(ctx), tagID); err != nil {
		sendJSONFailure(w, r, err, messages)
		return
	}
	sendJSON(w, http.StatusOK, TagResponse{Success: true})
}
