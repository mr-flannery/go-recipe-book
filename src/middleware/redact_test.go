package middleware

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestWideEventMiddleware_KeepsResetTokenOutOfLogsAndTraces(t *testing.T) {
	var logs bytes.Buffer
	original := slog.Default()
	defer slog.SetDefault(original)
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	spans := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans))

	var seen string
	handler := otelhttp.NewHandler(WideEventMiddleware(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		seen = r.URL.Query().Get("token")
	})), "test", otelhttp.WithTracerProvider(provider))
	req := httptest.NewRequest("GET", "/reset-password?lang=de&token=secret123", nil)
	req.Header.Set("Referer", "http://example.com/reset-password?token=secret123")
	handler.ServeHTTP(httptest.NewRecorder(), req)

	if seen != "secret123" {
		t.Errorf("expected the handler to get the token, got %q", seen)
	}
	if output := logs.String(); strings.Contains(output, "secret123") || !strings.Contains(output, "lang=de&token=REDACTED") {
		t.Errorf("unexpected log: %s", output)
	}
	query := ""
	for _, attribute := range spans.Ended()[0].Attributes() {
		if strings.Contains(attribute.Value.Emit(), "secret123") {
			t.Errorf("span contains the token in %s", attribute.Key)
		}
		if attribute.Key == "url.query" {
			query = attribute.Value.AsString()
		}
	}
	if query != "lang=de&token=REDACTED" {
		t.Errorf("unexpected query in span: %q", query)
	}
}
