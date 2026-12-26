package metricpoll

import (
	"context"
	"time"

	pkgOtlpApi "github.com/vendelev/sre-metrics/pkg/otlpmetrics/api"
)

// MinuteSource возвращает серии за все завершённые минуты диапазона [from, to), включая пустые.
type MinuteSource interface {
	Fetch(ctx context.Context, from, to time.Time) (pkgOtlpApi.Metrics, error)
}

// Snapshot возвращает текущие значения на момент начала опроса.
type Snapshot interface {
	Fetch(ctx context.Context, at time.Time) (pkgOtlpApi.Metrics, error)
}
