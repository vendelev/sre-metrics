package query

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	dResponse "github.com/vendelev/sre-metrics/billing/internal/domain/response"
)

// PrintQueue читает текущую глубину очереди печати.
type PrintQueue struct {
	db *sql.DB
}

// NewPrintQueue создаёт запрос на готовом пуле соединений.
func NewPrintQueue(db *sql.DB) *PrintQueue {
	return &PrintQueue{db: db}
}

// Fetch возвращает одну точку с размером очереди на момент опроса.
func (q *PrintQueue) Fetch(ctx context.Context, at time.Time) (dResponse.Metrics, error) {
	var depth int64
	err := q.db.QueryRowContext(ctx, `
		SELECT count(*)
		FROM cash_control_machine_task
		WHERE ccm_task_type = 'PRINT_CHECK'
		  AND ccm_task_status = '0'
		  AND deleted = false
	`).Scan(&depth)
	if err != nil {
		return dResponse.Metrics{}, fmt.Errorf("чтение глубины очереди печати: %w", err)
	}

	queue := dResponse.Series[int64]{Name: "billing.ccm.print.task.queue.depth", Unit: "{task}"}
	queue.Add(at, depth)
	return dResponse.Metrics{Integers: []dResponse.Series[int64]{queue}}, nil
}
