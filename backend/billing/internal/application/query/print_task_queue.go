package query

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	pkgOtlpApi "github.com/vendelev/sre-metrics/pkg/otlpmetrics/api"
)

// PrintTaskQueue читает текущую глубину очереди печати.
type PrintTaskQueue struct {
	db *sql.DB
}

// NewPrintTaskQueue создаёт запрос на готовом пуле соединений.
func NewPrintTaskQueue(db *sql.DB) *PrintTaskQueue {
	return &PrintTaskQueue{db: db}
}

// Fetch возвращает одну точку с размером очереди на момент опроса.
func (q *PrintTaskQueue) Fetch(ctx context.Context, at time.Time) (pkgOtlpApi.Metrics, error) {
	var depth int64
	err := q.db.QueryRowContext(ctx, `
		SELECT count(*)
		FROM cash_control_machine_task
		WHERE ccm_task_type = 'PRINT_CHECK'
		  AND ccm_task_status = '0'
		  AND deleted = false
	`).Scan(&depth)
	if err != nil {
		return pkgOtlpApi.Metrics{}, fmt.Errorf("чтение глубины очереди печати: %w", err)
	}

	queue := pkgOtlpApi.Series[int64]{Name: printTaskMetricPrefix + "queue.depth", Unit: printTaskUnit}
	queue.Add(at, depth)
	return pkgOtlpApi.Metrics{Integers: []pkgOtlpApi.Series[int64]{queue}}, nil
}
