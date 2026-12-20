// Package otel отправляет поминутные итоги печати через OTLP/HTTP.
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

// Recorder передаёт время начала минуты независимо от времени экспорта.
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
func (r *Recorder) Record(ctx context.Context, totals []dResponse.Totals) error {
	const taskUnit = "{task}"

	created := make([]metricdata.DataPoint[int64], len(totals))
	succeeded := make([]metricdata.DataPoint[int64], len(totals))
	duration := make([]metricdata.DataPoint[float64], len(totals))
	failed := make([]metricdata.DataPoint[int64], len(totals))
	for i, item := range totals {
		created[i] = metricdata.DataPoint[int64]{Time: item.Minute, Value: item.Created}
		succeeded[i] = metricdata.DataPoint[int64]{Time: item.Minute, Value: item.Succeeded}
		duration[i] = metricdata.DataPoint[float64]{Time: item.Minute, Value: item.DurationSeconds}
		failed[i] = metricdata.DataPoint[int64]{Time: item.Minute, Value: item.Failed}
	}
	scope := metricdata.ScopeMetrics{
		Scope: instrumentation.Scope{Name: "billing"},
		Metrics: []metricdata.Metrics{
			{
				Name: "cash.receipt.print.task.created.per.minute",
				Unit: taskUnit,
				Data: metricdata.Gauge[int64]{DataPoints: created},
			},
			{
				Name: "cash.receipt.print.task.succeeded.per.minute",
				Unit: taskUnit,
				Data: metricdata.Gauge[int64]{DataPoints: succeeded},
			},
			{
				Name: "cash.receipt.print.task.duration.per.minute",
				Unit: "s",
				Data: metricdata.Gauge[float64]{DataPoints: duration},
			},
			{
				Name: "cash.receipt.print.task.failed.per.minute",
				Unit: taskUnit,
				Data: metricdata.Gauge[int64]{DataPoints: failed},
			},
		},
	}
	data := metricdata.ResourceMetrics{
		Resource:     resource.Default(),
		ScopeMetrics: []metricdata.ScopeMetrics{scope},
	}
	if err := r.exporter.Export(ctx, &data); err != nil {
		return fmt.Errorf("отправка итогов печати: %w", err)
	}
	return nil
}

// Shutdown освобождает ресурсы экспортёра.
func (r *Recorder) Shutdown(ctx context.Context) error {
	return r.exporter.Shutdown(ctx)
}
