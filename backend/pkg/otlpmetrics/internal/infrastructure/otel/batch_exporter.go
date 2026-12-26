package otel

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/resource"

	pkgApi "github.com/vendelev/sre-metrics/pkg/otlpmetrics/api"
)

// BatchExporter передаёт исходное время каждой точки независимо от времени экспорта.
type BatchExporter struct {
	exporter *otlpmetrichttp.Exporter
	resource *resource.Resource
	scope    instrumentation.Scope
}

// NewBatchExporter создаёт экспортёр со стандартными настройками OTEL_*.
func NewBatchExporter(ctx context.Context, scopeName string) (*BatchExporter, error) {
	exporter, err := otlpmetrichttp.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("создание экспортёра OTLP: %w", err)
	}

	defaultResource := resource.Default()
	attrs := append(defaultResource.Attributes(), attribute.Bool("sre_metrics.preserve_timestamps", true))
	return &BatchExporter{
		exporter: exporter,
		resource: resource.NewWithAttributes(defaultResource.SchemaURL(), attrs...),
		scope:    instrumentation.Scope{Name: scopeName},
	}, nil
}

// Export отправляет серии одним пакетом, включая нулевые значения.
func (e *BatchExporter) Export(ctx context.Context, batch *pkgApi.Metrics) error {
	metrics := make([]metricdata.Metrics, 0, len(batch.Integers)+len(batch.Floats))
	for _, series := range batch.Integers {
		metrics = append(metrics, gauge(series))
	}
	for _, series := range batch.Floats {
		metrics = append(metrics, gauge(series))
	}
	scope := metricdata.ScopeMetrics{
		Scope:   e.scope,
		Metrics: metrics,
	}
	data := metricdata.ResourceMetrics{
		Resource:     e.resource,
		ScopeMetrics: []metricdata.ScopeMetrics{scope},
	}
	err := e.exporter.Export(ctx, &data)
	if err != nil {
		return exportError{cause: err}
	}
	return nil
}

func gauge[T pkgApi.Number](series pkgApi.Series[T]) metricdata.Metrics {
	points := make([]metricdata.DataPoint[T], len(series.Points))
	for i, point := range series.Points {
		points[i] = metricdata.DataPoint[T]{Time: point.Time, Value: point.Value, Attributes: point.Attributes}
	}
	return metricdata.Metrics{Name: series.Name, Unit: series.Unit, Data: metricdata.Gauge[T]{DataPoints: points}}
}

// Shutdown освобождает ресурсы экспортёра.
func (e *BatchExporter) Shutdown(ctx context.Context) error {
	return e.exporter.Shutdown(ctx)
}
