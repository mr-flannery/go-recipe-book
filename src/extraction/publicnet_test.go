package extraction

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsPublicAddress_RejectsInternalRanges(t *testing.T) {
	tests := map[string]bool{
		"93.184.215.14":        true,
		"2606:4700:4700::1111": true,
		"127.0.0.1":            false,
		"::1":                  false,
		"::ffff:127.0.0.1":     false,
		"0.0.0.0":              false,
		"10.1.2.3":             false,
		"172.16.0.1":           false,
		"192.168.1.1":          false,
		"169.254.169.254":      false,
		"100.64.0.1":           false,
		"fd12:3456::1":         false,
		"fe80::1":              false,
		"64:ff9b::a9fe:a9fe":   false,
		"2002:7f00:1::":        false,
		"255.255.255.255":      false,
		"224.0.0.1":            false,
	}
	for address, want := range tests {
		if got := isPublicAddress(netip.MustParseAddr(address)); got != want {
			t.Errorf("isPublicAddress(%s) = %v, want %v", address, got, want)
		}
	}
}

func TestFetchWebsiteContent_BlocksInternalServer(t *testing.T) {
	requested := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested = true
	}))
	defer server.Close()

	for _, address := range []string{server.URL, strings.Replace(server.URL, "127.0.0.1", "localhost", 1)} {
		_, _, err := FetchWebsiteContent(address)
		if !errors.Is(err, ErrBlockedAddress) {
			t.Errorf("%s: expected ErrBlockedAddress, got %v", address, err)
		}
		if !isPermanentFailure(err) {
			t.Errorf("%s: blocked address should not be retried", address)
		}
	}
	if requested {
		t.Error("internal server received a request")
	}
}

func TestFetchWebsiteContent_BlocksRedirectToInternalServer(t *testing.T) {
	requested := false
	internal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested = true
	}))
	defer internal.Close()
	redirecting := httptest.NewServer(http.RedirectHandler(internal.URL, http.StatusFound))
	defer redirecting.Close()

	// Only the first connection counts as public.
	connections := 0
	isAllowedAddress = func(netip.Addr) bool {
		connections++
		return connections == 1
	}
	t.Cleanup(func() { isAllowedAddress = isPublicAddress })

	_, _, err := FetchWebsiteContent(redirecting.URL)
	if !errors.Is(err, ErrBlockedAddress) {
		t.Errorf("expected ErrBlockedAddress, got %v", err)
	}
	if requested {
		t.Error("internal server received a request")
	}
}

func fakeYTDLP(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "yt-dlp"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

func TestDownloadYouTubeAudio_PassesOnlyTheVideoIDFromUserInput(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args")
	t.Setenv("ARGS_FILE", argsFile)
	fakeYTDLP(t, `printf '%s\n' "$@" > "$ARGS_FILE"`)

	_, _ = DownloadYouTubeAudio(context.Background(), "--exec=evil youtube.com/watch?v=dQw4w9WgXcQ")

	args, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(args), "evil") {
		t.Errorf("user input reached yt-dlp: %s", args)
	}
	if !strings.HasSuffix(string(args), "\nhttps://www.youtube.com/watch?v=dQw4w9WgXcQ\n") {
		t.Errorf("expected canonical URL as last argument, got: %s", args)
	}
}

func TestDownloadYouTubeAudio_StopsWhenContextIsCancelled(t *testing.T) {
	fakeYTDLP(t, "exec sleep 30")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := DownloadYouTubeAudio(ctx, "https://youtu.be/dQw4w9WgXcQ"); err == nil {
		t.Error("expected an error")
	}
}
