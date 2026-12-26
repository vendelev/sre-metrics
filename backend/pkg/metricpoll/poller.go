package metricpoll

import (
	"context"
	"time"
)

// Poller последовательно запускает опросы до отмены контекста.
type Poller struct {
	collector *Collector
	interval  time.Duration
	timeout   time.Duration
}

// NewPoller создаёт периодический опрос без запуска фоновой работы.
// Интервал и таймаут должны быть положительными.
func NewPoller(collector *Collector, interval, timeout time.Duration) *Poller {
	return &Poller{collector: collector, interval: interval, timeout: timeout}
}

// Run выполняет первый опрос сразу и ждёт завершения каждого опроса перед следующим.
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
