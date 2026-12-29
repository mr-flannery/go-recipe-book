package templates

import (
	"testing"
	"time"
)

func TestImageURL_ChangesWhenImageIsReplaced(t *testing.T) {
	firstUpload := time.UnixMicro(1000)
	secondUpload := time.UnixMicro(2000)

	if got := imageURL(7, &firstUpload); got != "/recipes/7/image?v=1000" {
		t.Errorf("unexpected image URL %q", got)
	}
	if got := imageURL(7, &secondUpload); got != "/recipes/7/image?v=2000" {
		t.Errorf("unexpected image URL %q", got)
	}
}

func TestImageURL_ReturnsEmptyStringWhenRecipeHasNoImage(t *testing.T) {
	if got := imageURL(7, nil); got != "" {
		t.Errorf("expected empty URL, got %q", got)
	}
	if got := thumbnailURL(7, nil); got != "" {
		t.Errorf("expected empty thumbnail URL, got %q", got)
	}
}

func TestThumbnailURL_RequestsThumbnailSize(t *testing.T) {
	updatedAt := time.UnixMicro(1000)
	if got := thumbnailURL(7, &updatedAt); got != "/recipes/7/image?v=1000&size=thumb" {
		t.Errorf("unexpected thumbnail URL %q", got)
	}
}
