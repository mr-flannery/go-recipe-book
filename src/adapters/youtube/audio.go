package youtube

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/mr-flannery/go-recipe-book/src/extraction"
)

// Without a limit, a hanging download would occupy a worker forever.
const audioDownloadTimeout = 10 * time.Minute

// Audio downloads the audio of a video with yt-dlp.
func (s *Source) Audio(ctx context.Context, videoID string) ([]byte, error) {
	ctx, span := tracer.Start(ctx, "extraction.audio_extract")
	defer span.End()

	audio, err := downloadAudio(ctx, videoID)
	if err != nil {
		return nil, fmt.Errorf("failed to download audio: %w", err)
	}
	return audio, nil
}

func downloadAudio(ctx context.Context, videoID string) ([]byte, error) {
	tempDir, err := os.MkdirTemp("", "yt-audio-*")
	if err != nil {
		return nil, extraction.TechnicalErrorf("failed to create temp directory: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(tempDir); err != nil {
			slog.Warn("Failed to clean up audio file", "video_id", videoID, "error", err)
		}
	}()

	outputPath := filepath.Join(tempDir, videoID+".mp3")

	ctx, cancel := context.WithTimeout(ctx, audioDownloadTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "yt-dlp",
		"-x",
		"--audio-format", "mp3",
		// The LLM provider rejects request bodies over 20 MB. 48 kbps mono is
		// enough for speech and fits roughly 40 minutes of audio.
		"--audio-quality", "48K",
		"--postprocessor-args", "ExtractAudio:-ac 1",
		"-o", outputPath,
		"--no-playlist",
		"--no-warnings",
		"--quiet",
		// Never pass user input: yt-dlp would parse it as an option if it starts with "-".
		"https://www.youtube.com/watch?v="+videoID,
	)
	// Killing yt-dlp leaves its ffmpeg child running, which keeps the output pipe open.
	cmd.WaitDelay = 5 * time.Second

	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, extraction.TechnicalErrorf("yt-dlp failed: %w, output: %s", err, string(output))
	}

	audio, err := os.ReadFile(outputPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, extraction.TechnicalErrorf("audio file was not created")
	}
	if err != nil {
		return nil, extraction.TechnicalErrorf("failed to read audio file: %w", err)
	}
	return audio, nil
}
