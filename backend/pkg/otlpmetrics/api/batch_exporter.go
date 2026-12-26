package api

import "context"

// BatchExporter синхронно отправляет готовые серии Gauge с исходным временем точек.
type BatchExporter interface {
	Export(ctx context.Context, batch *Metrics) error
	Shutdown(ctx context.Context) error
}
