// Package otel отправляет метрики биллинга через OTLP/HTTP.
package otel

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/resource"

	dResponse "github.com/vendelev/sre-metrics/billing/internal/domain/response"
)

// Recorder передаёт исходное время каждой точки независимо от времени экспорта.
type Recorder struct {
	exporter *otlpmetrichttp.Exporter
}

// NewRecorder создаёт экспортёр со стандартными настройками OTEL_*.
func NewRecorder(ctx context.Context) (*Recorder, error) {
	exporter, err := otlpmetrichttp.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("создание экспортёра OTLP: %w", err)
	}
	return &Recorder{exporter: exporter}, nil
}

// Record отправляет серии одним запросом, включая нулевые значения.
func (r *Recorder) Record(ctx context.Context, batch *dResponse.Metrics) error {
	metrics := make([]metricdata.Metrics, 0, len(batch.Integers)+len(batch.Floats))
	for _, series := range batch.Integers {
		metrics = append(metrics, gauge(series))
	}
	for _, series := range batch.Floats {
		metrics = append(metrics, gauge(series))
	}
	scope := metricdata.ScopeMetrics{
		Scope:   instrumentation.Scope{Name: "billing"},
		Metrics: metrics,
	}
	data := metricdata.ResourceMetrics{
		Resource:     resource.Default(),
		ScopeMetrics: []metricdata.ScopeMetrics{scope},
	}
	if err := r.exporter.Export(ctx, &data); err != nil {
		return fmt.Errorf("отправка метрик биллинга: %w", err)
	}
	return nil
}

func gauge[T dResponse.Number](series dResponse.Series[T]) metricdata.Metrics {
	points := make([]metricdata.DataPoint[T], len(series.Points))
	for i, point := range series.Points {
		points[i] = metricdata.DataPoint[T]{Time: point.Time, Value: point.Value}
	}
	return metricdata.Metrics{Name: series.Name, Unit: series.Unit, Data: metricdata.Gauge[T]{DataPoints: points}}
}

// Shutdown освобождает ресурсы экспортёра.
func (r *Recorder) Shutdown(ctx context.Context) error {
	return r.exporter.Shutdown(ctx)
}
