//go:build integration

package usecase

import (
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	aQuery "github.com/vendelev/sre-metrics/billing/internal/application/query"
	iOtel "github.com/vendelev/sre-metrics/billing/internal/infrastructure/otel"
	pkgOteltest "github.com/vendelev/sre-metrics/pkg/oteltest"
)

type testClock struct{ now time.Time }

func (c *testClock) Now() time.Time { return c.now }

func TestCollectClosedMinutes(t *testing.T) {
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
	ctx := t.Context()
	if _, err = db.ExecContext(ctx, "SET search_path = pg_temp, pg_catalog"); err != nil {
		t.Fatal(err)
	}
	receiver := pkgOteltest.NewReceiver(t)
	t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", receiver.URL())
	recorder, err := iOtel.NewRecorder(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := recorder.Shutdown(ctx); err != nil {
			t.Error(err)
		}
	}()
	start := time.Date(2026, 12, 20, 17, 27, 0, 0, time.UTC)
	clock := &testClock{now: start.Add(time.Minute)}
	collect := NewCollect(aQuery.NewTotals(db), recorder, clock)
	if err := collect.Run(ctx); err == nil {
		t.Fatal("ожидалась ошибка БД")
	}
	if _, err := db.ExecContext(ctx, `CREATE TEMP TABLE cash_control_machine_task
		(LIKE public.cash_control_machine_task INCLUDING DEFAULTS)`); err != nil {
		t.Fatal(err)
	}
	clock.now = start.Add(3*time.Minute - time.Second)
	if err := collect.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if err := collect.Run(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case sample := <-receiver.Samples():
		points := sample.Request.ResourceMetrics[0].ScopeMetrics[0].Metrics[0].GetGauge().DataPoints
		if len(points) != 2 || points[0].TimeUnixNano != uint64(start.UnixNano()) ||
			points[1].TimeUnixNano != uint64(start.Add(time.Minute).UnixNano()) {
			t.Fatalf("ожидались две завершённые минуты: %v", points)
		}
	case <-time.After(time.Second):
		t.Fatal("пропущенные минуты не отправлены")
	}
	select {
	case <-receiver.Samples():
		t.Fatal("повторная публикация в той же минуте")
	default:
	}
}
