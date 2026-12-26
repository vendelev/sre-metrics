package bootstrap_test

import (
	"context"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"

	pkgOteltest "github.com/vendelev/sre-metrics/pkg/oteltest"
	pkgOtlpApi "github.com/vendelev/sre-metrics/pkg/otlpmetrics/api"
	pkgOtlpBootstrap "github.com/vendelev/sre-metrics/pkg/otlpmetrics/bootstrap"
)

func TestBatchExporterOTLP(t *testing.T) {
	const scopeName = "batch-test"
	receiver := pkgOteltest.NewReceiver(t)
	t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", receiver.URL())
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "host.name=test-node,sre_metrics.preserve_timestamps=false")

	exporter, err := pkgOtlpBootstrap.NewBatchExporter(t.Context(), scopeName)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		shutdownErr := exporter.Shutdown(t.Context())
		if shutdownErr != nil {
			t.Error(shutdownErr)
		}
	}()

	start := time.Date(2026, 12, 20, 17, 27, 0, 0, time.UTC)
	next := start.Add(time.Minute)
	startNano, nextNano := uint64(start.UnixNano()), uint64(next.UnixNano())
	count := pkgOtlpApi.Series[int64]{Name: "test.batch.count", Unit: "{task}"}
	count.Add(start, 5)
	count.Points[0].Attributes = attribute.NewSet(attribute.Int64("ccm_id", 1))
	count.Add(next, 0)
	ratio := pkgOtlpApi.Series[float64]{Name: "test.batch.ratio", Unit: "1"}
	ratio.Add(start, 0.25)
	batch := pkgOtlpApi.Metrics{
		Integers: []pkgOtlpApi.Series[int64]{count},
		Floats:   []pkgOtlpApi.Series[float64]{ratio},
	}

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	err = exporter.Export(ctx, &batch)
	if err != nil {
		t.Fatal(err)
	}

	var sample pkgOteltest.Sample
	select {
	case sample = <-receiver.Samples():
	default:
		t.Fatal("отправка завершилась до приёма OTLP-пакета")
	}

	resources := sample.Request.GetResourceMetrics()
	if len(resources) != 1 {
		t.Fatalf("ожидался один ресурс, получено %d", len(resources))
	}
	var preserveTimestamps, node *commonpb.AnyValue
	for _, attr := range resources[0].GetResource().GetAttributes() {
		switch attr.GetKey() {
		case "sre_metrics.preserve_timestamps":
			preserveTimestamps = attr.GetValue()
		case "host.name":
			node = attr.GetValue()
		}
	}
	if !preserveTimestamps.GetBoolValue() || node.GetStringValue() != "test-node" {
		t.Fatalf("неверные атрибуты ресурса: %v", resources[0].GetResource())
	}
	scopes := resources[0].GetScopeMetrics()
	if len(scopes) != 1 || scopes[0].GetScope().GetName() != scopeName {
		t.Fatalf("ожидался один scope с именем %q, получено %v", scopeName, scopes)
	}
	metrics := scopes[0].GetMetrics()
	if len(metrics) != 2 {
		t.Fatalf("ожидались две серии, получено %d", len(metrics))
	}
	points := metrics[0].GetGauge().GetDataPoints()
	if metrics[0].GetName() != count.Name || metrics[0].GetUnit() != count.Unit || len(points) != 2 ||
		points[0].GetAsInt() != 5 || points[1].GetAsInt() != 0 ||
		points[0].GetTimeUnixNano() != startNano || points[1].GetTimeUnixNano() != nextNano {
		t.Fatalf("неверная целочисленная серия: %v", metrics[0])
	}
	attrs := points[0].GetAttributes()
	if len(attrs) != 1 || attrs[0].GetKey() != "ccm_id" || attrs[0].GetValue().GetIntValue() != 1 ||
		len(points[1].GetAttributes()) != 0 {
		t.Fatalf("неверные атрибуты точек: %v", points)
	}
	points = metrics[1].GetGauge().GetDataPoints()
	if metrics[1].GetName() != ratio.Name || metrics[1].GetUnit() != ratio.Unit || len(points) != 1 ||
		points[0].GetAsDouble() != 0.25 || points[0].GetTimeUnixNano() != startNano {
		t.Fatalf("неверная дробная серия: %v", metrics[1])
	}

	receiver.SetFail(true)
	rejectCtx, cancelReject := context.WithTimeout(t.Context(), 250*time.Millisecond)
	defer cancelReject()
	err = exporter.Export(rejectCtx, &batch)
	if err == nil {
		t.Fatal("экспортёр не вернул ошибку при отказе получателя")
	}
}
