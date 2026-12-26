// Package query читает метрики биллинга из PostgreSQL.
package query

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"go.opentelemetry.io/otel/attribute"

	pkgOtlpApi "github.com/vendelev/sre-metrics/pkg/otlpmetrics/api"
)

const printTaskMetricPrefix = "billing.ccm.print.task."
const printTaskUnit = "{task}"

// PrintTaskCreations считает новые задачи печати.
type PrintTaskCreations struct {
	db *sql.DB
}

// NewPrintTaskCreations создаёт запрос на готовом пуле соединений.
func NewPrintTaskCreations(db *sql.DB) *PrintTaskCreations {
	return &PrintTaskCreations{db: db}
}

// Fetch возвращает число новых задач за каждую минуту [from, to) и разбивку по ККТ.
func (q *PrintTaskCreations) Fetch(ctx context.Context, from, to time.Time) (pkgOtlpApi.Metrics, error) {
	rows, err := q.db.QueryContext(ctx, `
		WITH minutes AS (
			SELECT minute
			FROM generate_series($1::timestamptz, $2::timestamptz - interval '1 minute', interval '1 minute') AS minute
		), by_device AS (
			SELECT date_trunc('minute', created) AS minute, reference_ccm_id, count(*) AS tasks
			FROM cash_control_machine_task
			WHERE ccm_task_type = 'PRINT_CHECK' AND created >= $1 AND created < $2
			GROUP BY minute, reference_ccm_id
		), totals AS (
			SELECT minute, sum(tasks) AS total
			FROM by_device
			GROUP BY minute
		), active_devices AS (
			SELECT DISTINCT minutes.minute, task.reference_ccm_id
			FROM minutes
			JOIN cash_control_machine_task AS task
			  ON task.created >= minutes.minute + interval '1 minute' - interval '24 hours'
			 AND task.created < minutes.minute + interval '1 minute'
			WHERE task.ccm_task_type = 'PRINT_CHECK' AND task.reference_ccm_id IS NOT NULL
		)
		SELECT minutes.minute, NULL AS reference_ccm_id, COALESCE(totals.total, 0)
		FROM minutes
		LEFT JOIN totals USING (minute)
		UNION ALL
		SELECT active_devices.minute, active_devices.reference_ccm_id, COALESCE(by_device.tasks, 0)
		FROM active_devices
		LEFT JOIN by_device USING (minute, reference_ccm_id)
		ORDER BY minute, reference_ccm_id
	`, from, to)

	if err != nil {
		return pkgOtlpApi.Metrics{}, fmt.Errorf("чтение новых задач печати: %w", err)
	}

	// После полного обхода ошибку закрытия возвращает rows.Err().
	defer func() { _ = rows.Close() }()

	created := pkgOtlpApi.Series[int64]{Name: printTaskMetricPrefix + "created.per.minute", Unit: printTaskUnit}
	createdByDevice := pkgOtlpApi.Series[int64]{
		Name: printTaskMetricPrefix + "created.by.device.per.minute",
		Unit: printTaskUnit,
	}

	for rows.Next() {
		var minute time.Time
		var ccmID sql.NullInt64
		var total int64

		err = rows.Scan(&minute, &ccmID, &total)
		if err != nil {
			return pkgOtlpApi.Metrics{}, fmt.Errorf("чтение числа новых задач печати за минуту: %w", err)
		}

		if ccmID.Valid {
			createdByDevice.Points = append(createdByDevice.Points, pkgOtlpApi.Point[int64]{
				Time:       minute,
				Value:      total,
				Attributes: attribute.NewSet(attribute.Int64("ccm_id", ccmID.Int64)),
			})
			continue
		}

		created.Add(minute, total)
	}

	err = rows.Err()
	if err != nil {
		return pkgOtlpApi.Metrics{}, fmt.Errorf("получение поминутного числа новых задач печати: %w", err)
	}

	result := pkgOtlpApi.Metrics{Integers: []pkgOtlpApi.Series[int64]{created}}
	if len(createdByDevice.Points) != 0 {
		result.Integers = append(result.Integers, createdByDevice)
	}

	return result, nil
}
