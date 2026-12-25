// Package console периодически запускает сбор метрик.
package console

import (
	"context"
	"time"

	aUsecase "github.com/vendelev/sre-metrics/billing/internal/application/usecase"
)

// Poller последовательно опрашивает базу до отмены контекста.
type Poller struct {
	collector *aUsecase.Collector
	interval  time.Duration
	timeout   time.Duration
}

// NewPoller создаёт периодический опрос без запуска фоновой работы.
func NewPoller(collector *aUsecase.Collector, interval, timeout time.Duration) *Poller {
	return &Poller{collector: collector, interval: interval, timeout: timeout}
}

// Run выполняет первый опрос сразу и продолжает попытки после ошибок БД.
func (p *Poller) Run(ctx context.Context) {
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()
	for {
		queryCtx, cancel := context.WithTimeout(ctx, p.timeout)

		p.collector.Run(queryCtx)

		cancel()

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
