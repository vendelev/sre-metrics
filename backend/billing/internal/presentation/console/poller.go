// Package console периодически запускает сбор метрик.
package console

import (
	"context"
	"log/slog"
	"time"

	aUsecase "github.com/vendelev/sre-metrics/billing/internal/application/usecase"
)

// Poller последовательно опрашивает базу до отмены контекста.
type Poller struct {
	collect  *aUsecase.Collect
	interval time.Duration
	timeout  time.Duration
	logger   *slog.Logger
}

// NewPoller создаёт периодический опрос без запуска фоновой работы.
func NewPoller(collect *aUsecase.Collect, interval, timeout time.Duration, logger *slog.Logger) *Poller {
	return &Poller{collect: collect, interval: interval, timeout: timeout, logger: logger}
}

// Run выполняет первый опрос сразу и продолжает попытки после ошибок БД.
func (p *Poller) Run(ctx context.Context) {
	ticker := time.NewTicker(p.interval)
	defer ticker.Stop()
	for {
		queryCtx, cancel := context.WithTimeout(ctx, p.timeout)
		err := p.collect.Run(queryCtx)
		cancel()
		if err != nil && ctx.Err() == nil {
			// Ошибка драйвера может содержать адрес подключения или секреты.
			p.logger.Error("не удалось собрать или отправить поминутные итоги печати")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
