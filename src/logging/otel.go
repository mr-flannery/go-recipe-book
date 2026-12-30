package logging

import (
	"context"
	"log/slog"
	"os"

	"github.com/mr-flannery/go-recipe-book/src/utils"
	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/log/global"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	"go.opentelemetry.io/otel/sdk/resource"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

// ResourceAttributes tell the deployments apart. They belong to all traces, metrics and logs.
func ResourceAttributes() map[string]string {
	attributes := map[string]string{"deployment.environment.name": getEnvironmentName()}
	if deployID := os.Getenv("RAILWAY_DEPLOYMENT_ID"); deployID != "" {
		attributes["deployment.id"] = deployID
	}
	return attributes
}

func InitOTLPLogging(ctx context.Context) (func(context.Context) error, error) {
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" {
		slog.Info("OTEL_EXPORTER_OTLP_ENDPOINT not set, using stdout logging only")
		return func(context.Context) error { return nil }, nil
	}

	exporter, err := otlploghttp.New(ctx)
	if err != nil {
		return nil, err
	}

	serviceName := getServiceName()
	attributes := []attribute.KeyValue{semconv.ServiceName(serviceName), semconv.ServiceVersion(utils.GetCommitHash())}
	for key, value := range ResourceAttributes() {
		attributes = append(attributes, attribute.String(key, value))
	}
	// Without a schema, because Merge fails if it differs from that of the default resource, which
	// changes with updates of the SDK.
	res, err := resource.Merge(resource.Default(), resource.NewSchemaless(attributes...))
	if err != nil {
		return nil, err
	}

	processor := sdklog.NewBatchProcessor(exporter)
	provider := sdklog.NewLoggerProvider(
		sdklog.WithProcessor(processor),
		sdklog.WithResource(res),
	)

	global.SetLoggerProvider(provider)

	otelHandler := otelslog.NewHandler(serviceName)
	multiHandler := &multiHandler{
		handlers: []slog.Handler{
			// Not the default handler: it writes through the log package, which SetDefault redirects
			// to this handler, so that the first message would wait for itself forever.
			slog.NewTextHandler(os.Stderr, nil),
			otelHandler,
		},
	}
	slog.SetDefault(slog.New(multiHandler))

	slog.Info("OTLP log exporter configured")

	return provider.Shutdown, nil
}

type multiHandler struct {
	handlers []slog.Handler
}

func (m *multiHandler) Enabled(ctx context.Context, level slog.Level) bool {
	for _, h := range m.handlers {
		if h.Enabled(ctx, level) {
			return true
		}
	}
	return false
}

func (m *multiHandler) Handle(ctx context.Context, record slog.Record) error {
	for _, h := range m.handlers {
		if h.Enabled(ctx, record.Level) {
			if err := h.Handle(ctx, record); err != nil {
				return err
			}
		}
	}
	return nil
}

func (m *multiHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	handlers := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		handlers[i] = h.WithAttrs(attrs)
	}
	return &multiHandler{handlers: handlers}
}

func (m *multiHandler) WithGroup(name string) slog.Handler {
	handlers := make([]slog.Handler, len(m.handlers))
	for i, h := range m.handlers {
		handlers[i] = h.WithGroup(name)
	}
	return &multiHandler{handlers: handlers}
}
