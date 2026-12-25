// Package query читает метрики биллинга из PostgreSQL.
package query

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	dResponse "github.com/vendelev/sre-metrics/billing/internal/domain/response"
)

// PrintTasks читает итоги создания и выполнения задач печати.
type PrintTasks struct {
	db *sql.DB
}

// NewPrintTasks создаёт запрос на готовом пуле соединений.
func NewPrintTasks(db *sql.DB) *PrintTasks {
	return &PrintTasks{db: db}
}

// Fetch возвращает все минуты [from, to), включая пустые и строки с признаком удаления.
func (q *PrintTasks) Fetch(ctx context.Context, from, to time.Time) (dResponse.Metrics, error) {
	rows, err := q.db.QueryContext(ctx, `
		WITH tasks AS (
			SELECT created, completed, ccm_task_status, ccm_result_code, reference_ccm_id
			FROM cash_control_machine_task
			WHERE ccm_task_type = 'PRINT_CHECK'
			  AND ((created >= $1 AND created < $2) OR (completed >= $1 AND completed < $2))
		), by_device AS (
			SELECT date_trunc('minute', created) AS minute, reference_ccm_id, count(*) AS tasks
			FROM tasks
			WHERE created >= $1 AND created < $2
			GROUP BY minute, reference_ccm_id
		), creations AS (
			SELECT minute, sum(tasks) AS total,
			       max(tasks) FILTER (WHERE reference_ccm_id IS NOT NULL) AS max_per_device
			FROM by_device
			GROUP BY minute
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
			ceil(COALESCE(completions.duration_seconds, 0))::bigint,
			COALESCE(completions.failed, 0),
			COALESCE(creations.max_per_device, 0)
		FROM generate_series($1::timestamptz, $2::timestamptz - interval '1 minute', interval '1 minute') AS minutes(minute)
		LEFT JOIN creations USING (minute)
		LEFT JOIN completions USING (minute)
		ORDER BY minutes.minute
	`, from, to)
	if err != nil {
		return dResponse.Metrics{}, fmt.Errorf("чтение итогов задач печати: %w", err)
	}
	// После полного обхода ошибку закрытия возвращает rows.Err().
	defer func() { _ = rows.Close() }()
	const prefix = "billing.ccm.print.task."
	const taskUnit = "{task}"
	created := dResponse.Series[int64]{Name: prefix + "created.per.minute", Unit: taskUnit}
	succeeded := dResponse.Series[int64]{Name: prefix + "succeeded.per.minute", Unit: taskUnit}
	failed := dResponse.Series[int64]{Name: prefix + "failed.per.minute", Unit: taskUnit}
	maxPerDevice := dResponse.Series[int64]{Name: prefix + "max.per.device.per.minute", Unit: taskUnit}
	duration := dResponse.Series[int64]{Name: prefix + "duration.per.minute", Unit: "s"}
	for rows.Next() {
		var minute time.Time
		var total, printed, seconds, errors, peak int64
		if err := rows.Scan(&minute, &total, &printed, &seconds, &errors, &peak); err != nil {
			return dResponse.Metrics{}, fmt.Errorf("чтение итогов печати за минуту: %w", err)
		}
		created.Add(minute, total)
		succeeded.Add(minute, printed)
		failed.Add(minute, errors)
		maxPerDevice.Add(minute, peak)
		duration.Add(minute, seconds)
	}
	if err := rows.Err(); err != nil {
		return dResponse.Metrics{}, fmt.Errorf("получение поминутных итогов печати: %w", err)
	}
	return dResponse.Metrics{
		Integers: []dResponse.Series[int64]{created, succeeded, failed, maxPerDevice, duration},
	}, nil
}
