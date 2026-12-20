// Package query читает данные задач печати из PostgreSQL.
package query

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	dResponse "github.com/vendelev/sre-metrics/billing/internal/domain/response"
)

// Totals читает итоги одним запросом и одним снимком таблицы.
type Totals struct {
	db *sql.DB
}

// NewTotals создаёт запрос на готовом пуле соединений.
func NewTotals(db *sql.DB) *Totals {
	return &Totals{db: db}
}

// Fetch возвращает все минуты [from, to), включая пустые и строки с признаком удаления.
func (q *Totals) Fetch(ctx context.Context, from, to time.Time) ([]dResponse.Totals, error) {
	rows, err := q.db.QueryContext(ctx, `
		WITH tasks AS (
			SELECT created, completed, ccm_task_status, ccm_result_code
			FROM cash_control_machine_task
			WHERE ccm_task_type = 'PRINT_CHECK'
			  AND ((created >= $1 AND created < $2) OR (completed >= $1 AND completed < $2))
		), creations AS (
			SELECT date_trunc('minute', created) AS minute, count(*) AS total
			FROM tasks
			WHERE created >= $1 AND created < $2
			GROUP BY 1
		), completions AS (
			SELECT
				date_trunc('minute', completed) AS minute,
				count(*) FILTER (WHERE ccm_result_code = 0) AS succeeded,
				count(*) FILTER (WHERE ccm_result_code = 1) AS failed,
				sum(extract(epoch FROM completed - created)) FILTER (WHERE ccm_result_code = 0)  AS duration_seconds
			FROM tasks
			WHERE ccm_task_status = '2' AND completed >= $1 AND completed < $2
			GROUP BY minute
		)
		SELECT
			minutes.minute,
			COALESCE(creations.total, 0),
			COALESCE(completions.succeeded, 0),
			COALESCE(completions.duration_seconds, 0),
			COALESCE(completions.failed, 0)
		FROM generate_series($1::timestamptz, $2::timestamptz - interval '1 minute', interval '1 minute') AS minutes(minute)
		LEFT JOIN creations USING (minute)
		LEFT JOIN completions USING (minute)
		ORDER BY minutes.minute
	`, from, to)
	if err != nil {
		return nil, fmt.Errorf("чтение итогов задач печати: %w", err)
	}
	// После полного обхода ошибку закрытия возвращает rows.Err().
	defer func() { _ = rows.Close() }()
	var totals []dResponse.Totals
	for rows.Next() {
		var item dResponse.Totals
		if err := rows.Scan(&item.Minute, &item.Created, &item.Succeeded, &item.DurationSeconds, &item.Failed); err != nil {
			return nil, fmt.Errorf("чтение итогов за минуту: %w", err)
		}
		totals = append(totals, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("получение поминутных итогов: %w", err)
	}
	return totals, nil
}
