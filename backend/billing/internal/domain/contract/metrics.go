// Package contract определяет границы модуля billing.
package contract

import (
	"context"
	"time"

	dResponse "github.com/vendelev/sre-metrics/billing/internal/domain/response"
)

// MinuteSource возвращает серии за все завершённые минуты диапазона [from, to), включая пустые.
type MinuteSource interface {
	Fetch(ctx context.Context, from, to time.Time) (dResponse.Metrics, error)
}

type Snapshot interface {
	Fetch(ctx context.Context, at time.Time) (dResponse.Metrics, error)
}

// Recorder отправляет серии всех успешно опрошенных источников одним пакетом.
type Recorder interface {
	Record(context.Context, *dResponse.Metrics) error
}
