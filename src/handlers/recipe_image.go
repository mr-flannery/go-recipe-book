package handlers

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/logging"
	"github.com/mr-flannery/go-recipe-book/src/models"
	"github.com/mr-flannery/go-recipe-book/src/utils"
)

// RecipeImageHandler is public, like the recipe page itself.
func (h *Handler) RecipeImageHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	logging.Add(ctx, "action", "recipe.image")

	recipeID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil {
		http.Error(w, "Image not found", http.StatusNotFound)
		return
	}
	logging.Add(ctx, "recipe.id", recipeID)

	loadImage := h.RecipeStore.GetImage
	size := r.URL.Query().Get("size")
	if size == models.ImageSizeThumbnail {
		loadImage = h.RecipeStore.GetThumbnail
	} else {
		size = "full"
	}

	if ifNoneMatch := r.Header.Get("If-None-Match"); ifNoneMatch != "" {
		updatedAt, err := h.RecipeStore.GetImageUpdatedAt(ctx, recipeID)
		if err != nil {
			respondImageError(ctx, w, err)
			return
		}
		if etag := imageETag(updatedAt, size); etagMatches(ifNoneMatch, etag) {
			setImageCacheHeaders(w, r, updatedAt, etag)
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}

	image, err := loadImage(ctx, recipeID)
	if err != nil {
		respondImageError(ctx, w, err)
		return
	}

	contentType, ok := utils.DetectImageContentType(image.Data)
	if !ok {
		logging.Add(ctx, "error", "stored image has an unsupported format")
		http.Error(w, "Image not found", http.StatusNotFound)
		return
	}

	setImageCacheHeaders(w, r, image.UpdatedAt, imageETag(image.UpdatedAt, size))
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(image.Data))
}

func respondImageError(ctx context.Context, w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		http.Error(w, "Image not found", http.StatusNotFound)
		return
	}
	clientDisconnected := ctx.Err() != nil
	if !clientDisconnected {
		logging.AddError(ctx, err, "Failed to load recipe image")
	}
	http.Error(w, "Failed to load image", http.StatusInternalServerError)
}

func imageETag(updatedAt time.Time, size string) string {
	return `"` + models.ImageVersion(updatedAt) + "-" + size + `"`
}

func etagMatches(ifNoneMatch, etag string) bool {
	for candidate := range strings.SplitSeq(ifNoneMatch, ",") {
		candidate = strings.TrimPrefix(strings.TrimSpace(candidate), "W/")
		if candidate == etag || candidate == "*" {
			return true
		}
	}
	return false
}

// setImageCacheHeaders allows caching without revalidation only if the URL
// names the version being served. Any other URL could show a replaced image.
func setImageCacheHeaders(w http.ResponseWriter, r *http.Request, updatedAt time.Time, etag string) {
	cacheControl := "private, no-cache"
	if r.URL.Query().Get("v") == models.ImageVersion(updatedAt) {
		cacheControl = "private, max-age=31536000, immutable"
	}
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("ETag", etag)
}
