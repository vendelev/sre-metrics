package bootstrap

import (
	"context"

	pkgApi "github.com/vendelev/sre-metrics/pkg/otlpmetrics/api"
	iOtel "github.com/vendelev/sre-metrics/pkg/otlpmetrics/internal/infrastructure/otel"
)

// NewBatchExporter открывает пакетный экспортёр с заданным именем scope.
// После последней отправки вызывающий освобождает его через Shutdown.
func NewBatchExporter(ctx context.Context, scopeName string) (pkgApi.BatchExporter, error) {
	exporter, err := iOtel.NewBatchExporter(ctx, scopeName)
	if err != nil {
		return nil, err
	}
	return exporter, nil
}
