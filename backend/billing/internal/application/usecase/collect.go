// Package usecase реализует сбор итогов задач печати.
package usecase

import (
	"context"
	"time"

	aQuery "github.com/vendelev/sre-metrics/billing/internal/application/query"
	dContract "github.com/vendelev/sre-metrics/billing/internal/domain/contract"
	pkgClock "github.com/vendelev/sre-metrics/pkg/clock"
)

// Collect передаёт регистратору только успешно прочитанные итоги.
type Collect struct {
	query    *aQuery.Totals
	recorder dContract.Recorder
	clock    pkgClock.Clock
	next     time.Time
}

// NewCollect связывает запрос и регистратор метрик.
func NewCollect(query *aQuery.Totals, recorder dContract.Recorder, clock pkgClock.Clock) *Collect {
	return &Collect{query: query, recorder: recorder, clock: clock}
}

// Run последовательно публикует завершённые минуты. После сбоя повторяет пропущенный диапазон.
func (c *Collect) Run(ctx context.Context) error {
	end := c.clock.Now().UTC().Truncate(time.Minute)
	if c.next.IsZero() {
		c.next = end.Add(-time.Minute)
	}
	if !c.next.Before(end) {
		return nil
	}
	totals, err := c.query.Fetch(ctx, c.next, end)
	if err != nil {
		return err
	}
	if err := c.recorder.Record(ctx, totals); err != nil {
		return err
	}
	c.next = end
	return nil
}
