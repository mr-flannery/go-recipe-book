package handlers

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/models"
	"github.com/mr-flannery/go-recipe-book/src/store/mocks"
	"github.com/mr-flannery/go-recipe-book/src/testutil"
)

var imageUpdatedAt = time.UnixMicro(1000)

func imageStore(original, thumbnail []byte) *mocks.MockRecipeStore {
	return &mocks.MockRecipeStore{
		GetImageUpdatedAtFunc: func(ctx context.Context, recipeID int) (time.Time, error) {
			return imageUpdatedAt, nil
		},
		GetImageFunc: func(ctx context.Context, recipeID int) (models.RecipeImage, error) {
			return models.RecipeImage{Data: original, UpdatedAt: imageUpdatedAt}, nil
		},
		GetThumbnailFunc: func(ctx context.Context, recipeID int) (models.RecipeImage, error) {
			return models.RecipeImage{Data: thumbnail, UpdatedAt: imageUpdatedAt}, nil
		},
	}
}

func requestImage(recipeStore *mocks.MockRecipeStore, url, ifNoneMatch string) *httptest.ResponseRecorder {
	h := &Handler{RecipeStore: recipeStore}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /recipes/{id}/image", h.RecipeImageHandler)

	req := httptest.NewRequest(http.MethodGet, url, nil)
	if ifNoneMatch != "" {
		req.Header.Set("If-None-Match", ifNoneMatch)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestRecipeImageHandler_ServesImageWithDetectedContentType(t *testing.T) {
	original, thumbnail := testutil.PNGImage(t, 20, 20), testutil.JPEGImage(t, 10, 10)

	tests := []struct {
		name            string
		url             string
		wantBody        []byte
		wantContentType string
		wantETag        string
	}{
		{"original", "/recipes/1/image?v=1000", original, "image/png", `"1000-full"`},
		{"thumbnail", "/recipes/1/image?v=1000&size=thumb", thumbnail, "image/jpeg", `"1000-thumb"`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := requestImage(imageStore(original, thumbnail), tt.url, "")

			if rec.Code != http.StatusOK {
				t.Fatalf("expected status 200, got %d", rec.Code)
			}
			if !bytes.Equal(rec.Body.Bytes(), tt.wantBody) {
				t.Error("unexpected body")
			}
			for header, want := range map[string]string{
				"Content-Type":           tt.wantContentType,
				"X-Content-Type-Options": "nosniff",
				"ETag":                   tt.wantETag,
				"Cache-Control":          "private, max-age=31536000, immutable",
			} {
				if got := rec.Header().Get(header); got != want {
					t.Errorf("expected %s %q, got %q", header, want, got)
				}
			}
		})
	}
}

func TestRecipeImageHandler_RequiresRevalidationWhenVersionIsMissingOrOutdated(t *testing.T) {
	for _, url := range []string{"/recipes/1/image", "/recipes/1/image?v=999"} {
		rec := requestImage(imageStore(testutil.PNGImage(t, 1, 1), nil), url, "")
		if got := rec.Header().Get("Cache-Control"); got != "private, no-cache" {
			t.Errorf("%s: unexpected Cache-Control %q", url, got)
		}
	}
}

func TestRecipeImageHandler_ReturnsNotModifiedWithoutLoadingImageWhenETagMatches(t *testing.T) {
	recipeStore := imageStore(nil, nil)
	recipeStore.GetImageFunc = func(ctx context.Context, recipeID int) (models.RecipeImage, error) {
		t.Error("expected image not to be loaded")
		return models.RecipeImage{}, nil
	}

	for _, ifNoneMatch := range []string{`"1000-full"`, `W/"1000-full"`, `"other", "1000-full"`} {
		rec := requestImage(recipeStore, "/recipes/1/image", ifNoneMatch)
		if rec.Code != http.StatusNotModified {
			t.Errorf("%s: expected status 304, got %d", ifNoneMatch, rec.Code)
		}
		if rec.Body.Len() != 0 {
			t.Errorf("%s: expected empty body", ifNoneMatch)
		}
		if got := rec.Header().Get("ETag"); got != `"1000-full"` {
			t.Errorf("%s: unexpected ETag %q", ifNoneMatch, got)
		}
	}
}

func TestRecipeImageHandler_ServesImageWhenETagIsOutdated(t *testing.T) {
	image := testutil.PNGImage(t, 1, 1)
	for _, ifNoneMatch := range []string{`"999-full"`, `"1000-thumb"`} {
		rec := requestImage(imageStore(image, nil), "/recipes/1/image", ifNoneMatch)
		if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), image) {
			t.Errorf("%s: expected image with status 200, got %d", ifNoneMatch, rec.Code)
		}
	}
}

func TestRecipeImageHandler_ReturnsNotFoundWhenThereIsNoServableImage(t *testing.T) {
	tests := []struct {
		name        string
		store       *mocks.MockRecipeStore
		url         string
		ifNoneMatch string
	}{
		{"recipe has no image", &mocks.MockRecipeStore{}, "/recipes/1/image", ""},
		{"recipe has no image and client has ETag", &mocks.MockRecipeStore{}, "/recipes/1/image", `"1000-full"`},
		{"recipe ID is not a number", &mocks.MockRecipeStore{}, "/recipes/abc/image", ""},
		{"stored data is not an image", imageStore([]byte("<script>alert(1)</script>"), nil), "/recipes/1/image", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rec := requestImage(tt.store, tt.url, tt.ifNoneMatch); rec.Code != http.StatusNotFound {
				t.Errorf("expected status 404, got %d", rec.Code)
			}
		})
	}
}

func TestRecipeImageHandler_ReturnsInternalServerErrorWhenStoreFails(t *testing.T) {
	recipeStore := &mocks.MockRecipeStore{
		GetImageFunc: func(ctx context.Context, recipeID int) (models.RecipeImage, error) {
			return models.RecipeImage{}, errors.New("database error")
		},
	}
	if rec := requestImage(recipeStore, "/recipes/1/image", ""); rec.Code != http.StatusInternalServerError {
		t.Errorf("expected status 500, got %d", rec.Code)
	}
}
