package templates

import (
	"fmt"
	"strconv"
	"time"
)

const ImageSizeThumbnail = "thumb"

// ImageVersion identifies the content of a recipe's image in URLs and ETags.
func ImageVersion(updatedAt time.Time) string {
	return strconv.FormatInt(updatedAt.UnixMicro(), 10)
}

// imageURL returns an empty string if the recipe has no image.
func imageURL(recipeID int, updatedAt *time.Time) string {
	if updatedAt == nil {
		return ""
	}
	return fmt.Sprintf("/recipes/%d/image?v=%s", recipeID, ImageVersion(*updatedAt))
}

func thumbnailURL(recipeID int, updatedAt *time.Time) string {
	if updatedAt == nil {
		return ""
	}
	return imageURL(recipeID, updatedAt) + "&size=" + ImageSizeThumbnail
}
