//go:build integration

package console

import (
	"bytes"
	"context"
	"database/sql"
	"log/slog"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	aQuery "github.com/vendelev/sre-metrics/billing/internal/application/query"
	aUsecase "github.com/vendelev/sre-metrics/billing/internal/application/usecase"
	dContract "github.com/vendelev/sre-metrics/billing/internal/domain/contract"
	pkgClock "github.com/vendelev/sre-metrics/pkg/clock"
	pkgOteltest "github.com/vendelev/sre-metrics/pkg/oteltest"
	pkgOtlpBootstrap "github.com/vendelev/sre-metrics/pkg/otlpmetrics/bootstrap"
)

type signalWriter struct {
	written chan struct{}
}

func (w signalWriter) Write(data []byte) (int, error) {
	if bytes.Contains(data, []byte("чтение итогов задач печати:")) {
		select {
		case w.written <- struct{}{}:
		default:
		}
	}
	return len(data), nil
}

func TestPollerRecoversFromDatabaseError(t *testing.T) {
	url := os.Getenv("BILLING_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("BILLING_TEST_DATABASE_URL не задан")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	db.SetMaxOpenConns(1)
	if _, err = db.ExecContext(t.Context(), "SET search_path = pg_temp, pg_catalog"); err != nil {
		t.Fatal(err)
	}
	receiver := pkgOteltest.NewReceiver(t)
	t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", receiver.URL())
	recorder, err := pkgOtlpBootstrap.NewBatchExporter(t.Context(), "billing")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := recorder.Shutdown(t.Context()); err != nil {
			t.Error(err)
		}
	}()
	logs := make(chan struct{}, 1)
	logger := slog.New(slog.NewTextHandler(signalWriter{written: logs}, nil))
	collector := aUsecase.NewCollector(
		recorder,
		pkgClock.RealTime{},
		nil,
		[]dContract.MinuteSource{aQuery.NewPrintTasks(db)},
		logger,
	)
	poller := NewPoller(collector, 20*time.Millisecond, time.Second)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		poller.Run(ctx)
	}()
	defer func() {
		cancel()
		<-done
	}()
	select {
	case <-logs:
	case <-time.After(5 * time.Second):
		t.Fatal("ошибка БД не обнаружена")
	}
	select {
	case <-receiver.Samples():
		t.Fatal("получены метрики при ошибке БД")
	default:
	}
	if _, err := db.ExecContext(t.Context(), `CREATE TEMP TABLE cash_control_machine_task
		(LIKE public.cash_control_machine_task INCLUDING DEFAULTS)`); err != nil {
		t.Fatal(err)
	}
	select {
	case <-receiver.Samples():
	case <-time.After(5 * time.Second):
		t.Fatal("опрос не восстановился")
	}
}
