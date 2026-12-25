//go:build integration

package bootstrap

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	pkgOteltest "github.com/vendelev/sre-metrics/pkg/oteltest"
)

func TestRunWithPostgresAndOTLP(t *testing.T) {
	url := os.Getenv("BILLING_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("BILLING_TEST_DATABASE_URL не задан")
	}
	receiver := pkgOteltest.NewReceiver(t)
	t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", receiver.URL())
	t.Setenv("BILLING_DATABASE_URL", url)
	t.Setenv("BILLING_POLL_INTERVAL", "100ms")
	t.Setenv("BILLING_QUERY_TIMEOUT", "1s")
	t.Setenv("BILLING_SHUTDOWN_TIMEOUT", "1s")
	logger := slog.New(slog.DiscardHandler)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, logger)
	}()
	defer cancel()
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	for {
		select {
		case err := <-done:
			t.Fatalf("сборщик завершился до экспорта метрик: %v", err)
		case sample := <-receiver.Samples():
			got := map[string]bool{}
			for _, resource := range sample.Request.ResourceMetrics {
				for _, scope := range resource.ScopeMetrics {
					for _, item := range scope.Metrics {
						got[item.Name] = true
					}
				}
			}
			if got["billing.ccm.print.task.created.per.minute"] &&
				got["billing.ccm.print.task.succeeded.per.minute"] &&
				got["billing.ccm.print.task.max.per.device.per.minute"] &&
				got["billing.ccm.print.task.queue.depth"] &&
				got["billing.bill.created.per.minute"] {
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
