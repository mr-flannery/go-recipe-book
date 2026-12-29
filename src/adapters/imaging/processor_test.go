package imaging

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/recipes"
)

func TestWithThumbnailGenerator_WaitsUntilOtherGenerationIsDone(t *testing.T) {
	processor := NewProcessor()
	started, release := make(chan struct{}), make(chan struct{})
	go processor.WithThumbnailGenerator(context.Background(), func(recipes.ThumbnailGenerator) error {
		close(started)
		<-release
		return nil
	})
	<-started

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	err := processor.WithThumbnailGenerator(ctx, func(recipes.ThumbnailGenerator) error {
		t.Error("expected only one generation at a time")
		return nil
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("expected waiting to end with the context, got %v", err)
	}

	close(release)
	hasRun := false
	if err := processor.WithThumbnailGenerator(context.Background(), func(recipes.ThumbnailGenerator) error {
		hasRun = true
		return nil
	}); err != nil || !hasRun {
		t.Errorf("expected the slot to be free again, got %v", err)
	}
}
