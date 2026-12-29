package youtube

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mr-flannery/go-recipe-book/src/extraction"
)

func fakeYTDLP(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "yt-dlp"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

func TestAudio_ReturnsDownloadedFileOfVideo(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args")
	t.Setenv("ARGS_FILE", argsFile)
	fakeYTDLP(t, `printf '%s\n' "$@" > "$ARGS_FILE"
while [ "$1" != "-o" ]; do shift; done
printf mp3 > "$2"`)

	audio, err := NewSource("").Audio(context.Background(), "dQw4w9WgXcQ")
	if err != nil || string(audio) != "mp3" {
		t.Errorf("expected the audio file, got %q, %v", audio, err)
	}

	args, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(args), "\nhttps://www.youtube.com/watch?v=dQw4w9WgXcQ\n") {
		t.Errorf("expected canonical URL as last argument, got: %s", args)
	}
}

func TestAudio_FailsWhenNoFileWasCreated(t *testing.T) {
	fakeYTDLP(t, "exit 0")
	if _, err := NewSource("").Audio(context.Background(), "dQw4w9WgXcQ"); !extraction.IsTechnical(err) {
		t.Errorf("expected a technical error, got %v", err)
	}
}

func TestAudio_StopsWhenContextIsCancelled(t *testing.T) {
	fakeYTDLP(t, "exec sleep 30")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := NewSource("").Audio(ctx, "dQw4w9WgXcQ"); err == nil {
		t.Error("expected an error")
	}
}

func TestMetadata_SendsAPIKeyOnlyAsHeader(t *testing.T) {
	var header http.Header
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header = r.Header.Clone()
		w.Write([]byte(`{"items": [{"snippet": {"title": "Cappuccino Pie", "description": "113g butter"}}]}`))
	}))
	t.Cleanup(server.Close)
	source := NewSource("secret-key")
	source.APIBaseURL = server.URL

	metadata, err := source.Metadata(context.Background(), "dQw4w9WgXcQ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if metadata.Title != "Cappuccino Pie" || metadata.Description != "113g butter" {
		t.Errorf("unexpected metadata: %+v", metadata)
	}
	if got := header.Get("X-Goog-Api-Key"); got != "secret-key" {
		t.Errorf("expected API key header, got %q", got)
	}
}

func TestMetadata_ReadsVideoPageWhenAPIFails(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	t.Cleanup(api.Close)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`"title":"From page","shortDescription":"page description"`))
	}))
	t.Cleanup(server.Close)
	source := NewSource("key")
	source.APIBaseURL = api.URL
	source.BaseURL = server.URL

	metadata, err := source.Metadata(context.Background(), "dQw4w9WgXcQ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if metadata.Description != "page description" {
		t.Errorf("expected description from video page, got %q", metadata.Description)
	}
}
