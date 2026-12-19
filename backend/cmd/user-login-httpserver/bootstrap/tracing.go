package bootstrap

import (
	"context"
	"fmt"
	"net/http"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// tracing создаётся без фоновых задач; exporter подключается до запуска HTTP.
type tracing struct {
	provider *sdktrace.TracerProvider
}

type originalURLKey struct{}

func newTracing() *tracing {
	return &tracing{provider: sdktrace.NewTracerProvider(sdktrace.WithResource(resource.Environment()))}
}

func (t *tracing) start(ctx context.Context) error {
	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return fmt.Errorf("создание экспортёра трейсов: %w", err)
	}
	t.provider.RegisterSpanProcessor(sdktrace.NewBatchSpanProcessor(exporter))
	return ctx.Err()
}

func (t *tracing) handler(next http.Handler) http.Handler {
	restoreURL := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		original := r.Context().Value(originalURLKey{}).(*http.Request)
		r.URL = original.URL
		next.ServeHTTP(w, r)
	})
	instrumented := otelhttp.NewHandler(restoreURL, "user-login HTTP",
		otelhttp.WithTracerProvider(t.provider),
		otelhttp.WithPropagators(propagation.TraceContext{}),
	)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Query может содержать секреты: инструментирование видит только путь,
		// а обработчик получает исходный URL без изменения контракта запроса.
		safe := r.Clone(context.WithValue(r.Context(), originalURLKey{}, r))
		safe.URL.RawQuery = ""
		safe.URL.ForceQuery = false
		instrumented.ServeHTTP(w, safe)
	})
}

func (t *tracing) shutdown(ctx context.Context) error {
	return t.provider.Shutdown(ctx)
}
