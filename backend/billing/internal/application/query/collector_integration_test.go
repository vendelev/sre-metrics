//go:build integration

package query_test

import (
	"bytes"
	"database/sql"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"

	aQuery "github.com/vendelev/sre-metrics/billing/internal/application/query"
	pkgMetricpoll "github.com/vendelev/sre-metrics/pkg/metricpoll"
	pkgOteltest "github.com/vendelev/sre-metrics/pkg/oteltest"
	pkgOtlpBootstrap "github.com/vendelev/sre-metrics/pkg/otlpmetrics/bootstrap"
)

type testClock struct{ now time.Time }

func (c *testClock) Now() time.Time { return c.now }

func TestCollectClosedMinutesAndQueue(t *testing.T) {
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
	recorder, err := pkgOtlpBootstrap.NewBatchExporter(ctx, "billing")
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
	if _, err := db.ExecContext(ctx, `CREATE TEMP TABLE cash_control_machine_task
		(LIKE public.cash_control_machine_task INCLUDING DEFAULTS)`); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	collect := pkgMetricpoll.NewCollector(
		recorder.Export,
		clock,
		[]pkgMetricpoll.Snapshot{aQuery.NewPrintQueue(db)},
		[]pkgMetricpoll.MinuteSource{aQuery.NewPrintTasks(db), aQuery.NewBills(db)},
		logger,
	)
	readMetrics := func() map[string]*metricspb.Metric {
		t.Helper()
		select {
		case sample := <-receiver.Samples():
			metrics := make(map[string]*metricspb.Metric)
			for _, metric := range sample.Request.ResourceMetrics[0].ScopeMetrics[0].Metrics {
				if _, exists := metrics[metric.Name]; exists {
					t.Fatalf("серия %q повторяется в пакете", metric.Name)
				}
				metrics[metric.Name] = metric
			}
			return metrics
		case <-time.After(time.Second):
			t.Fatal("пакет метрик не получен")
			return nil
		}
	}
	const queue = "billing.ccm.print.task.queue.depth"
	const bills = "billing.bill.created.per.minute"
	const created = "billing.ccm.print.task.created.per.minute"
	checkQueue := func(metric *metricspb.Metric, want int64) {
		t.Helper()
		points := metric.GetGauge().GetDataPoints()
		if len(points) != 1 || points[0].GetAsInt() != want ||
			points[0].TimeUnixNano != uint64(clock.now.UnixNano()) {
			t.Fatalf("ожидалась одна точка очереди со значением %d на момент %s: %v", want, clock.now, metric)
		}
	}
	collect.Run(ctx)
	if !strings.Contains(logs.String(), "чтение счетов:") {
		t.Fatalf("ожидалась ошибка чтения счетов в логе: %s", logs.String())
	}
	metrics := readMetrics()
	if len(metrics) != 6 || metrics[created] == nil || metrics[bills] != nil {
		t.Fatalf("ожидались только метрики печати и очереди: %v", metrics)
	}
	checkQueue(metrics[queue], 0)
	if _, err := db.ExecContext(ctx, `CREATE TEMP TABLE person_bill (LIKE public.person_bill)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO cash_control_machine_task (ccm_task_type, ccm_task_status, created, reference_ccm_id, deleted)
		VALUES ('PRINT_CHECK', '0', $1, 1, false),
		       ('PRINT_CHECK', '0', $1, 2, false),
		       ('PRINT_CHECK', '0', $1, NULL, false),
		       ('PRINT_CHECK', '0', $1, 1, true),
		       ('PRINT_CHECK', '2', $1, 1, false),
		       ('OTHER', '0', $1, 1, false)
	`, start.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	clock.now = start.Add(2*time.Minute + 25*time.Second)
	logs.Reset()
	collect.Run(ctx)
	if logs.Len() != 0 {
		t.Fatalf("неожиданная ошибка опроса: %s", logs.String())
	}
	metrics = readMetrics()
	if len(metrics) != 7 || metrics[bills] == nil {
		t.Fatalf("ожидались все серии: %v", metrics)
	}
	checkQueue(metrics[queue], 3)
	for name, metric := range metrics {
		if name == queue {
			continue
		}
		points := metric.GetGauge().GetDataPoints()
		if name == bills {
			if len(points) != 2 || points[0].TimeUnixNano != uint64(start.UnixNano()) {
				t.Fatalf("не восстановлена пропущенная минута счетов: %v", points)
			}
			points = points[1:]
		}
		if len(points) != 1 || points[0].TimeUnixNano != uint64(start.Add(time.Minute).UnixNano()) {
			t.Fatalf("ожидалась только следующая минута: %v", metric)
		}
	}
	if _, err := db.ExecContext(ctx, `UPDATE cash_control_machine_task SET ccm_task_status = '2'
		WHERE reference_ccm_id = 2`); err != nil {
		t.Fatal(err)
	}
	clock.now = clock.now.Add(time.Second)
	collect.Run(ctx)
	if logs.Len() != 0 {
		t.Fatalf("неожиданная ошибка повторного опроса: %s", logs.String())
	}
	metrics = readMetrics()
	if len(metrics) != 1 {
		t.Fatalf("при повторном опросе в той же минуте ожидалась только очередь: %v", metrics)
	}
	checkQueue(metrics[queue], 2)

	// Убираем из временной таблицы колонку, которую использует только запрос очереди.
	if _, err := db.ExecContext(ctx, `ALTER TABLE cash_control_machine_task DROP COLUMN deleted`); err != nil {
		t.Fatal(err)
	}
	clock.now = clock.now.Add(time.Minute)
	collect.Run(ctx)
	if !strings.Contains(logs.String(), "чтение глубины очереди печати:") {
		t.Fatalf("ожидалась ошибка чтения очереди в логе: %s", logs.String())
	}
	metrics = readMetrics()
	if len(metrics) != 6 || metrics[bills] == nil || metrics[queue] != nil {
		t.Fatalf("при ошибке чтения очереди ожидались только поминутные серии: %v", metrics)
	}
}
