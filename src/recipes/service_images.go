package recipes

import (
	"context"
	"log/slog"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/domain"
)

// ServableImage is an image along with the type to declare when sending it to a browser.
type ServableImage struct {
	RecipeImage
	ContentType string
}

func (s *Service) GetImageUpdatedAt(ctx context.Context, recipeID int) (time.Time, error) {
	return s.repo.GetImageUpdatedAt(ctx, recipeID)
}

// GetImage returns domain.ErrNotFound if there is no image, or if it is not of a supported type.
func (s *Service) GetImage(ctx context.Context, recipeID int) (ServableImage, error) {
	image, err := s.repo.GetImage(ctx, recipeID)
	return s.servable(ctx, recipeID, image, err)
}

// GetThumbnail is like GetImage, but returns a smaller version of the image if there is one.
func (s *Service) GetThumbnail(ctx context.Context, recipeID int) (ServableImage, error) {
	image, err := s.loadThumbnail(ctx, recipeID)
	return s.servable(ctx, recipeID, image, err)
}

// servable checks the type here, because older uploads were stored without a check.
func (s *Service) servable(ctx context.Context, recipeID int, image RecipeImage, err error) (ServableImage, error) {
	if err != nil {
		return ServableImage{}, err
	}
	contentType, ok := s.images.DetectContentType(image.Data)
	if !ok {
		slog.WarnContext(ctx, "Stored image has an unsupported format", "recipe_id", recipeID)
		return ServableImage{}, domain.ErrNotFound
	}
	return ServableImage{RecipeImage: image, ContentType: contentType}, nil
}

func (s *Service) loadThumbnail(ctx context.Context, recipeID int) (RecipeImage, error) {
	thumbnail, err := s.repo.GetThumbnail(ctx, recipeID)
	if err != nil {
		return RecipeImage{}, err
	}
	if !thumbnail.IsGenerated {
		return s.addMissingThumbnail(ctx, recipeID)
	}
	if len(thumbnail.Data) == 0 {
		return s.repo.GetImage(ctx, recipeID)
	}
	return thumbnail.RecipeImage, nil
}

// addMissingThumbnail generates and stores the thumbnail of an image that was
// stored before thumbnails were introduced.
func (s *Service) addMissingThumbnail(ctx context.Context, recipeID int) (RecipeImage, error) {
	var result RecipeImage
	err := s.images.WithThumbnailGenerator(ctx, func(generate ThumbnailGenerator) error {
		// Another request may have stored it while this one was waiting.
		thumbnail, err := s.repo.GetThumbnail(ctx, recipeID)
		if err != nil {
			return err
		}
		if thumbnail.IsGenerated && len(thumbnail.Data) > 0 {
			result = thumbnail.RecipeImage
			return nil
		}
		result, err = s.repo.GetImage(ctx, recipeID)
		if err != nil || thumbnail.IsGenerated {
			return err
		}

		data := smallerOrEmpty(ctx, generate, result.Data)
		// The work is done, so it is kept even if the client has disconnected.
		if err := s.repo.SetMissingThumbnail(context.WithoutCancel(ctx), recipeID, data, result.UpdatedAt); err != nil {
			slog.ErrorContext(ctx, "Failed to store generated thumbnail", "recipe_id", recipeID, "error", err)
		}
		if len(data) > 0 {
			result.Data = data
		}
		return nil
	})
	if err != nil {
		return RecipeImage{}, err
	}
	return result, nil
}

func (s *Service) generateThumbnail(ctx context.Context, image []byte) ([]byte, error) {
	if len(image) == 0 {
		return nil, nil
	}
	var thumbnail []byte
	err := s.images.WithThumbnailGenerator(ctx, func(generate ThumbnailGenerator) error {
		thumbnail = smallerOrEmpty(ctx, generate, image)
		return nil
	})
	return thumbnail, err
}

// smallerOrEmpty returns a non-nil empty slice if the original should be
// served instead, which is stored so that generation is not attempted again.
func smallerOrEmpty(ctx context.Context, generate ThumbnailGenerator, image []byte) []byte {
	thumbnail, err := generate(image)
	if err != nil {
		slog.WarnContext(ctx, "Failed to generate thumbnail, serving the original", "error", err)
		return []byte{}
	}
	if len(thumbnail) >= len(image) {
		return []byte{}
	}
	return thumbnail
}
