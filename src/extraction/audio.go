package extraction

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

type AudioDownloadResult struct {
	FilePath string
	Cleanup  func() error
}

// Without a limit, a hanging download would occupy a worker forever.
const audioDownloadTimeout = 10 * time.Minute

func DownloadYouTubeAudio(ctx context.Context, videoURL string) (*AudioDownloadResult, error) {
	videoID, err := ExtractVideoID(videoURL)
	if err != nil {
		return nil, err
	}

	tempDir, err := os.MkdirTemp("", "yt-audio-*")
	if err != nil {
		return nil, technicalErrorf("failed to create temp directory: %w", err)
	}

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
		// Not videoURL: yt-dlp would parse user input starting with "-" as an option.
		"https://www.youtube.com/watch?v="+videoID,
	)
	// Killing yt-dlp leaves its ffmpeg child running, which keeps the output pipe open.
	cmd.WaitDelay = 5 * time.Second

	output, err := cmd.CombinedOutput()
	if err != nil {
		os.RemoveAll(tempDir)
		return nil, technicalErrorf("yt-dlp failed: %w, output: %s", err, string(output))
	}

	if _, err := os.Stat(outputPath); os.IsNotExist(err) {
		os.RemoveAll(tempDir)
		return nil, technicalErrorf("audio file was not created")
	}

	return &AudioDownloadResult{
		FilePath: outputPath,
		Cleanup: func() error {
			return os.RemoveAll(tempDir)
		},
	}, nil
}
