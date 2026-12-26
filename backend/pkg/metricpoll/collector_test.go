package metricpoll_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	pkgMetricpoll "github.com/vendelev/sre-metrics/pkg/metricpoll"
	pkgOtlpApi "github.com/vendelev/sre-metrics/pkg/otlpmetrics/api"
)

// Синхронизация через канал проверяет одновременный запуск без зависимости от скорости БД.
type pairedSource struct {
	name string
	peer chan struct{}
}

func (s pairedSource) Fetch(ctx context.Context, from, to time.Time) (pkgOtlpApi.Metrics, error) {
	select {
	case s.peer <- struct{}{}:
	case <-s.peer:
	case <-ctx.Done():
		return pkgOtlpApi.Metrics{}, ctx.Err()
	}
	series := pkgOtlpApi.Series[float64]{Name: s.name}
	for minute := from; minute.Before(to); minute = minute.Add(time.Minute) {
		series.Add(minute, 0.5)
	}
	return pkgOtlpApi.Metrics{Floats: []pkgOtlpApi.Series[float64]{series}}, nil
}

type testClock struct{ now time.Time }

func (c *testClock) Now() time.Time { return c.now }

func TestCollectRetriesFailedBatch(t *testing.T) {
	clock := &testClock{now: time.Now().UTC().Truncate(time.Minute)}
	peer := make(chan struct{})
	var batch pkgOtlpApi.Metrics
	// Отказ без сетевых повторов позволяет проверить границы следующего опроса.
	export := func(_ context.Context, metrics *pkgOtlpApi.Metrics) error {
		batch = *metrics
		return errors.New("ошибка отправки")
	}
	logger := slog.New(slog.DiscardHandler)
	collect := pkgMetricpoll.NewCollector(
		export,
		clock,
		nil,
		[]pkgMetricpoll.MinuteSource{
			pairedSource{name: "a", peer: peer},
			pairedSource{name: "b", peer: peer},
		},
		logger,
	)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	for minutes := 1; minutes <= 2; minutes++ {
		collect.Run(ctx)
		series := batch.Floats
		if len(series) != 2 || len(series[0].Points) != minutes || len(series[1].Points) != minutes {
			t.Fatalf("ожидались обе серии за %d мин.: %v", minutes, series)
		}
		clock.now = clock.now.Add(time.Minute)
	}
}
