// Package imaging inspects and scales images.
package imaging

import (
	"context"

	"github.com/mr-flannery/go-recipe-book/src/logging"
	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

// Processor implements recipes.ImageProcessor.
type Processor struct {
	// thumbnailSlot limits thumbnail generation to one image at a time, because
	// a decoded image can take up a large part of a small instance's memory.
	thumbnailSlot chan struct{}
}

func NewProcessor() *Processor {
	return &Processor{thumbnailSlot: make(chan struct{}, 1)}
}

func (p *Processor) DetectContentType(data []byte) (string, bool) {
	return detectContentType(data)
}

func (p *Processor) WithThumbnailGenerator(ctx context.Context, use func(generate recipes.ThumbnailGenerator) error) error {
	select {
	case p.thumbnailSlot <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-p.thumbnailSlot }()

	return use(func(image []byte) ([]byte, error) {
		thumbnail, err := generateThumbnail(image)
		if err != nil {
			logging.Add(ctx, "image.thumbnail_error", err.Error())
		}
		return thumbnail, err
	})
}
