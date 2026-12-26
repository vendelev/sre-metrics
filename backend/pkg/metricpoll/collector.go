package metricpoll

import (
	"context"
	"log/slog"
	"sync"
	"time"

	pkgClock "github.com/vendelev/sre-metrics/pkg/clock"
	pkgOtlpApi "github.com/vendelev/sre-metrics/pkg/otlpmetrics/api"
)

// Collector собирает один пакет метрик и хранит границы поминутных источников.
type Collector struct {
	minuteSources []minuteSource
	snapshots     []Snapshot
	export        func(context.Context, *pkgOtlpApi.Metrics) error
	clock         pkgClock.Clock
	logger        *slog.Logger
}

type minuteSource struct {
	query MinuteSource
	next  time.Time
}

// NewCollector связывает источники с функцией синхронной отправки пакета.
func NewCollector(
	export func(context.Context, *pkgOtlpApi.Metrics) error,
	clock pkgClock.Clock,
	snapshots []Snapshot,
	minuteSources []MinuteSource,
	logger *slog.Logger,
) *Collector {
	sources := make([]minuteSource, len(minuteSources))
	for i, query := range minuteSources {
		sources[i].query = query
	}
	return &Collector{minuteSources: sources, snapshots: snapshots, export: export, clock: clock, logger: logger}
}

// Run параллельно читает завершённые минуты и текущие значения и отправляет пакет.
// Вызовы одного Collector должны выполняться последовательно.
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

	errs := make([]error, len(c.minuteSources))

	var metrics pkgOtlpApi.Metrics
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

	err := c.export(ctx, &metrics)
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

func addItem(mu *sync.Mutex, metrics *pkgOtlpApi.Metrics, result pkgOtlpApi.Metrics) {
	mu.Lock()
	metrics.Integers = append(metrics.Integers, result.Integers...)
	metrics.Floats = append(metrics.Floats, result.Floats...)
	mu.Unlock()
}
