// Package usecase реализует сбор метрик биллинга.
package usecase

import (
	"context"
	"log/slog"
	"sync"
	"time"

	dContract "github.com/vendelev/sre-metrics/billing/internal/domain/contract"
	dResponse "github.com/vendelev/sre-metrics/billing/internal/domain/response"
	pkgClock "github.com/vendelev/sre-metrics/pkg/clock"
)

// Collector передаёт регистратору только успешно прочитанные итоги.
type Collector struct {
	minuteSources []minuteSource
	snapshots     []dContract.Snapshot
	recorder      dContract.Recorder
	clock         pkgClock.Clock
	logger        *slog.Logger
}

type minuteSource struct {
	query dContract.MinuteSource
	next  time.Time
}

// NewCollector связывает источники с общим регистратором метрик.
func NewCollector(
	recorder dContract.Recorder,
	clock pkgClock.Clock,
	snapshots []dContract.Snapshot,
	mSource []dContract.MinuteSource,
	logger *slog.Logger,
) *Collector {
	sources := make([]minuteSource, len(mSource))
	for i, query := range mSource {
		sources[i].query = query
	}
	return &Collector{minuteSources: sources, snapshots: snapshots, recorder: recorder, clock: clock, logger: logger}
}

// Run параллельно читает завершённые минуты и текущие значения. Опросы запускаются последовательно.
func (c *Collector) Run(ctx context.Context) {
	at := c.clock.Now().UTC()
	end := at.Truncate(time.Minute)
	queryCtx := ctx
	if deadline, ok := ctx.Deadline(); ok {
		// Оставляем пятую часть бюджета на отправку, даже если один запрос завис.
		var cancel context.CancelFunc
		queryCtx, cancel = context.WithDeadline(ctx, deadline.Add(-time.Until(deadline)/5))
		defer cancel()
	}

	queueIndex := len(c.minuteSources) + len(c.snapshots)
	errs := make([]error, queueIndex)

	var metrics dResponse.Metrics
	var batchMu sync.Mutex
	var wg sync.WaitGroup
	for iMS := range c.minuteSources {
		minuteSource := &c.minuteSources[iMS]
		if minuteSource.next.IsZero() {
			minuteSource.next = end.Add(-time.Minute)
		}
		if !minuteSource.next.Before(end) {
			continue
		}

		wg.Go(func() {
			result, err := minuteSource.query.Fetch(queryCtx, minuteSource.next, end)
			if err == nil {
				addItem(&batchMu, &metrics, result)
			} else {
				c.logger.Error(err.Error())
				errs[iMS] = err
			}
		})
	}

	for iS := range c.snapshots {
		snapshot := c.snapshots[iS]

		wg.Go(func() {
			result, err := snapshot.Fetch(queryCtx, at)
			if err == nil {
				addItem(&batchMu, &metrics, result)
			} else {
				c.logger.Error(err.Error())
			}
		})
	}

	wg.Wait()

	if len(metrics.Integers)+len(metrics.Floats) == 0 {
		c.logger.Error("метрики не найдены")
		return
	}

	err := c.recorder.Record(ctx, &metrics)
	if err != nil {
		c.logger.Error(err.Error())
		return
	}

	for i := range c.minuteSources {
		if errs[i] == nil && c.minuteSources[i].next.Before(end) {
			c.minuteSources[i].next = end
		}
	}
}

func addItem(mu *sync.Mutex, metrics *dResponse.Metrics, result dResponse.Metrics) {
	mu.Lock()
	metrics.Integers = append(metrics.Integers, result.Integers...)
	metrics.Floats = append(metrics.Floats, result.Floats...)
	mu.Unlock()
}
