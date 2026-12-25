package usecase

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	dContract "github.com/vendelev/sre-metrics/billing/internal/domain/contract"
	dResponse "github.com/vendelev/sre-metrics/billing/internal/domain/response"
)

// Синхронизация через канал проверяет одновременный запуск без зависимости от скорости БД.
type pairedSource struct {
	name string
	peer chan struct{}
}

func (s pairedSource) Fetch(ctx context.Context, from, to time.Time) (dResponse.Metrics, error) {
	select {
	case s.peer <- struct{}{}:
	case <-s.peer:
	case <-ctx.Done():
		return dResponse.Metrics{}, ctx.Err()
	}
	series := dResponse.Series[float64]{Name: s.name}
	for minute := from; minute.Before(to); minute = minute.Add(time.Minute) {
		series.Add(minute, 0.5)
	}
	return dResponse.Metrics{Floats: []dResponse.Series[float64]{series}}, nil
}

// Отказ без сетевых повторов позволяет проверить границы следующего опроса.
type failingRecorder struct {
	batch dResponse.Metrics
}

func (r *failingRecorder) Record(_ context.Context, batch *dResponse.Metrics) error {
	r.batch = *batch
	return errors.New("ошибка отправки")
}

type testClock struct{ now time.Time }

func (c *testClock) Now() time.Time { return c.now }

func TestCollectRetriesFailedBatch(t *testing.T) {
	clock := &testClock{now: time.Now().UTC().Truncate(time.Minute)}
	peer := make(chan struct{})
	recorder := &failingRecorder{}
	logger := slog.New(slog.DiscardHandler)
	collect := NewCollector(
		recorder,
		clock,
		nil,
		[]dContract.MinuteSource{
			pairedSource{name: "a", peer: peer},
			pairedSource{name: "b", peer: peer},
		},
		logger,
	)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	for minutes := 1; minutes <= 2; minutes++ {
		collect.Run(ctx)
		series := recorder.batch.Floats
		if len(series) != 2 || len(series[0].Points) != minutes || len(series[1].Points) != minutes {
			t.Fatalf("ожидались обе серии за %d мин.: %v", minutes, series)
		}
		clock.now = clock.now.Add(time.Minute)
	}
}
