//go:build integration

package bootstrap_test

import (
	"context"
	"database/sql"
	"log/slog"
	"os"
	"testing"
	"time"

	"go.uber.org/dig"

	billingBootstrap "github.com/vendelev/sre-metrics/billing/bootstrap"
	billingConfig "github.com/vendelev/sre-metrics/billing/config"
	pkgOteltest "github.com/vendelev/sre-metrics/pkg/oteltest"
	pkgOtlpApi "github.com/vendelev/sre-metrics/pkg/otlpmetrics/api"
)

func TestShutdownAfterAppBuildFailure(t *testing.T) {
	url := os.Getenv("BILLING_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("BILLING_TEST_DATABASE_URL не задан")
	}
	receiver := pkgOteltest.NewReceiver(t)
	t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", receiver.URL())
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	container := dig.New()
	err := container.Provide(func() billingConfig.Config {
		return billingConfig.Config{DatabaseURL: url, PollInterval: time.Minute, QueryTimeout: time.Second}
	})
	if err != nil {
		t.Fatal(err)
	}
	err = container.Provide(func() *slog.Logger { return slog.New(slog.DiscardHandler) })
	if err != nil {
		t.Fatal(err)
	}
	err = billingBootstrap.Provide(ctx, container)
	if err != nil {
		t.Fatal(err)
	}

	var shutdown billingBootstrap.Shutdown
	var db *sql.DB
	var exporter pkgOtlpApi.BatchExporter
	err = container.Invoke(func(stop billingBootstrap.Shutdown, pool *sql.DB, batchExporter pkgOtlpApi.BatchExporter) {
		shutdown, db, exporter = stop, pool, batchExporter
	})
	if err != nil {
		t.Fatal(err)
	}

	series := pkgOtlpApi.Series[int64]{Name: "test.billing.shutdown"}
	series.Add(time.Now(), 1)
	batch := pkgOtlpApi.Metrics{Integers: []pkgOtlpApi.Series[int64]{series}}
	_, dbErr := db.ExecContext(ctx, "SELECT 1")
	exportErr := exporter.Export(ctx, &batch)

	// Часы намеренно не зарегистрированы: ресурсы открываются, сборка App завершается ошибкой.
	buildErr := container.Invoke(func(*billingBootstrap.App) {})
	shutdownErr := shutdown(ctx)

	if dbErr != nil || exportErr != nil {
		t.Fatalf("ресурсы не работали до остановки: PostgreSQL: %v, OTLP: %v", dbErr, exportErr)
	}
	if buildErr == nil {
		t.Error("ожидалась ошибка сборки приложения без часов")
	}
	if shutdownErr != nil {
		t.Fatal(shutdownErr)
	}
	if ctx.Err() != nil {
		t.Fatal(ctx.Err())
	}
	_, err = db.ExecContext(ctx, "SELECT 1")
	if err == nil {
		t.Error("после остановки пул PostgreSQL остался открыт")
	}
	err = exporter.Export(ctx, &batch)
	if err == nil {
		t.Error("после остановки экспортёр продолжил отправку")
	}
}
