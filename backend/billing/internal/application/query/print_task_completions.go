package query

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	pkgOtlpApi "github.com/vendelev/sre-metrics/pkg/otlpmetrics/api"
)

// PrintTaskCompletions считает итоги выполнения задач печати.
type PrintTaskCompletions struct {
	db *sql.DB
}

// NewPrintTaskCompletions создаёт запрос на готовом пуле соединений.
func NewPrintTaskCompletions(db *sql.DB) *PrintTaskCompletions {
	return &PrintTaskCompletions{db: db}
}

// Fetch возвращает успехи, ошибки и суммарную длительность успешных задач за каждую минуту [from, to).
func (q *PrintTaskCompletions) Fetch(ctx context.Context, from, to time.Time) (pkgOtlpApi.Metrics, error) {
	rows, err := q.db.QueryContext(ctx, `
		WITH completions AS (
			SELECT
				date_trunc('minute', completed) AS minute,
				count(*) FILTER (WHERE ccm_result_code = 0) AS succeeded,
				count(*) FILTER (WHERE ccm_result_code = 1) AS failed,
				sum(extract(epoch FROM completed - created)) FILTER (WHERE ccm_result_code = 0) AS duration_seconds
			FROM cash_control_machine_task
			WHERE ccm_task_type = 'PRINT_CHECK' AND ccm_task_status = '2'
			  AND completed >= $1 AND completed < $2
			GROUP BY minute
		)
		SELECT
			minutes.minute,
			COALESCE(completions.succeeded, 0),
			COALESCE(completions.failed, 0),
			ceil(COALESCE(completions.duration_seconds, 0))::bigint
		FROM generate_series($1::timestamptz, $2::timestamptz - interval '1 minute', interval '1 minute') AS minutes(minute)
		LEFT JOIN completions USING (minute)
		ORDER BY minutes.minute
	`, from, to)

	if err != nil {
		return pkgOtlpApi.Metrics{}, fmt.Errorf("чтение итогов выполнения задач печати: %w", err)
	}

	// После полного обхода ошибку закрытия возвращает rows.Err().
	defer func() { _ = rows.Close() }()

	succeeded := pkgOtlpApi.Series[int64]{Name: printTaskMetricPrefix + "succeeded.per.minute", Unit: printTaskUnit}
	failed := pkgOtlpApi.Series[int64]{Name: printTaskMetricPrefix + "failed.per.minute", Unit: printTaskUnit}
	duration := pkgOtlpApi.Series[int64]{Name: printTaskMetricPrefix + "duration.per.minute", Unit: "s"}

	for rows.Next() {
		var minute time.Time
		var printed, failedCount, seconds int64

		err = rows.Scan(&minute, &printed, &failedCount, &seconds)
		if err != nil {
			return pkgOtlpApi.Metrics{}, fmt.Errorf("чтение итогов выполнения задач печати за минуту: %w", err)
		}

		succeeded.Add(minute, printed)
		failed.Add(minute, failedCount)
		duration.Add(minute, seconds)
	}

	err = rows.Err()
	if err != nil {
		return pkgOtlpApi.Metrics{}, fmt.Errorf("получение поминутных итогов выполнения задач печати: %w", err)
	}

	return pkgOtlpApi.Metrics{Integers: []pkgOtlpApi.Series[int64]{succeeded, failed, duration}}, nil
}
