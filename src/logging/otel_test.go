package logging

import (
	"context"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInitOTLPLogging_ExportsLogsWithDeployment(t *testing.T) {
	received := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received <- string(body)
	}))
	defer server.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", server.URL)
	t.Setenv("RAILWAY_ENVIRONMENT", "recipe-book-pr-21")
	t.Setenv("RAILWAY_GIT_COMMIT_SHA", "abc123")
	original, output, flags := slog.Default(), log.Writer(), log.Flags()
	defer func() {
		slog.SetDefault(original)
		log.SetOutput(output)
		log.SetFlags(flags)
	}()

	shutdown, err := InitOTLPLogging(context.Background())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	slog.Info("hello from the test")
	if err := shutdown(context.Background()); err != nil {
		t.Fatalf("failed to export: %v", err)
	}

	body := <-received
	for _, want := range []string{"hello from the test", "deployment.environment.name", "recipe-book-pr-21", "abc123"} {
		if !strings.Contains(body, want) {
			t.Errorf("expected %q in the exported logs", want)
		}
	}
}
