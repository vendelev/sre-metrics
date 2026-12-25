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
		if shutdownErr := recorder.Shutdown(t.Context()); shutdownErr != nil {
			t.Error(shutdownErr)
		}
	}()
	start := time.Date(2026, 12, 20, 17, 27, 0, 0, time.UTC)
	count := dResponse.Series[int64]{Name: "billing.test.count", Unit: "{task}"}
	count.Add(start, 5)
	count.Add(start.Add(time.Minute), 0)
	ratio := dResponse.Series[float64]{Name: "billing.test.ratio", Unit: "1"}
	ratio.Add(start, 0.25)
	err = recorder.Record(t.Context(), &dResponse.Metrics{
		Integers: []dResponse.Series[int64]{count},
		Floats:   []dResponse.Series[float64]{ratio},
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case sample := <-receiver.Samples():
		metrics := sample.Request.ResourceMetrics[0].ScopeMetrics[0].Metrics
		points := metrics[0].GetGauge().GetDataPoints()
		if metrics[0].Name != count.Name || metrics[0].Unit != count.Unit || len(points) != 2 ||
			points[0].GetAsInt() != 5 || points[1].GetAsInt() != 0 ||
			points[1].TimeUnixNano != uint64(start.Add(time.Minute).UnixNano()) {
			t.Fatalf("неверная целочисленная серия: %v", metrics[0])
		}
		points = metrics[1].GetGauge().GetDataPoints()
		if metrics[1].Name != ratio.Name || len(points) != 1 || points[0].GetAsDouble() != 0.25 {
			t.Fatalf("неверная дробная серия: %v", metrics[1])
		}
	case <-time.After(time.Second):
		t.Fatal("OTLP-экспорт не получен")
	}
}
