//go:build integration

package bootstrap

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/vendelev/sre-metrics/billing/config"
	pkgOteltest "github.com/vendelev/sre-metrics/pkg/oteltest"
)

func TestRunWithPostgresAndOTLP(t *testing.T) {
	url := os.Getenv("BILLING_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("BILLING_TEST_DATABASE_URL не задан")
	}
	receiver := pkgOteltest.NewReceiver(t)
	t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", receiver.URL())
	logger := slog.New(slog.DiscardHandler)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, config.Config{
			DatabaseURL:     url,
			PollInterval:    100 * time.Millisecond,
			QueryTimeout:    time.Second,
			ShutdownTimeout: time.Second,
		}, logger)
	}()
	defer cancel()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case sample := <-receiver.Samples():
			got := map[string]bool{}
			for _, resource := range sample.Request.ResourceMetrics {
				for _, scope := range resource.ScopeMetrics {
					for _, item := range scope.Metrics {
						got[item.Name] = true
					}
				}
			}
			if got["cash.receipt.print.task.created.per.minute"] &&
				got["cash.receipt.print.task.succeeded.per.minute"] {
				cancel()
				select {
				case err := <-done:
					if err != nil {
						t.Fatal(err)
					}
					return
				case <-deadline.C:
					t.Fatal("сборщик не остановился")
				}
			}
		case <-deadline.C:
			t.Fatal("метрики не экспортированы")
		}
	}
}
