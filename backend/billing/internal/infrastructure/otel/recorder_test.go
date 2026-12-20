package otel

import (
	"testing"
	"time"

	dResponse "github.com/vendelev/sre-metrics/billing/internal/domain/response"
	pkgOteltest "github.com/vendelev/sre-metrics/pkg/oteltest"
)

func TestRecorderOTLPExport(t *testing.T) {
	receiver := pkgOteltest.NewReceiver(t)
	t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", receiver.URL())
	recorder, err := NewRecorder(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := recorder.Shutdown(t.Context()); err != nil {
			t.Error(err)
		}
	}()
	start := time.Date(2026, 12, 20, 17, 27, 0, 0, time.UTC)
	totals := []dResponse.Totals{
		{Minute: start, Created: 5, Succeeded: 3, Failed: 1, DurationSeconds: 7.5},
		{Minute: start.Add(time.Minute)},
		{Minute: start.Add(2 * time.Minute), Succeeded: 2},
	}
	if err := recorder.Record(t.Context(), totals); err != nil {
		t.Fatal(err)
	}
	want := map[string][]int64{
		"cash.receipt.print.task.created.per.minute":   {5, 0, 0},
		"cash.receipt.print.task.succeeded.per.minute": {3, 0, 2},
		"cash.receipt.print.task.failed.per.minute":    {1, 0, 0},
	}
	durationSeen := false
	select {
	case sample := <-receiver.Samples():
		for _, resource := range sample.Request.ResourceMetrics {
			for _, scope := range resource.ScopeMetrics {
				for _, item := range scope.Metrics {
					if item.Name == "cash.receipt.print.task.duration.per.minute" {
						if item.Unit != "s" {
							t.Fatalf("единица длительности: %q, ожидалось s", item.Unit)
						}
						points := item.GetGauge().GetDataPoints()
						if len(points) != len(totals) {
							t.Fatalf("неверное количество точек длительности: %d", len(points))
						}
						for i, point := range points {
							if point.GetAsDouble() != totals[i].DurationSeconds ||
								point.TimeUnixNano != uint64(totals[i].Minute.UnixNano()) {
								t.Fatalf("неверная точка длительности: %v", point)
							}
						}
						durationSeen = true
						continue
					}
					values, ok := want[item.Name]
					points := item.GetGauge().GetDataPoints()
					if !ok || len(points) != len(values) {
						t.Fatalf("неожиданная метрика: %v", item)
					}
					if item.Unit != "{task}" {
						t.Fatalf("единица %s: %q, ожидалось {task}", item.Name, item.Unit)
					}
					for i, point := range points {
						if point.GetAsInt() != values[i] || point.TimeUnixNano != uint64(totals[i].Minute.UnixNano()) {
							t.Fatalf("неверная точка %s: %v", item.Name, point)
						}
					}
					delete(want, item.Name)
				}
			}
		}
		if len(want) != 0 || !durationSeen {
			t.Fatalf("нет метрик: %v", want)
		}
	case <-time.After(time.Second):
		t.Fatal("OTLP-экспорт не получен")
	}
}
