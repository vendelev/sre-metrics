package query

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	dResponse "github.com/vendelev/sre-metrics/billing/internal/domain/response"
)

// Bills считает созданные счета независимо от оплаты.
type Bills struct {
	db *sql.DB
}

// NewBills создаёт запрос на готовом пуле соединений.
func NewBills(db *sql.DB) *Bills {
	return &Bills{db: db}
}

// Fetch возвращает число неудалённых счетов за каждую минуту [from, to).
func (q *Bills) Fetch(ctx context.Context, from, to time.Time) (dResponse.Metrics, error) {
	rows, err := q.db.QueryContext(ctx, `
		WITH bills AS (
			SELECT date_trunc('minute', created) AS minute, count(*) AS total
			FROM person_bill
			WHERE created >= $1 AND created < $2 AND NOT deleted AND NOT is_deleted
			GROUP BY minute
		)
		SELECT minutes.minute, COALESCE(bills.total, 0)
		FROM generate_series($1::timestamptz, $2::timestamptz - interval '1 minute', interval '1 minute') AS minutes(minute)
		LEFT JOIN bills USING (minute)
		ORDER BY minutes.minute
	`, from, to)
	if err != nil {
		return dResponse.Metrics{}, fmt.Errorf("чтение счетов: %w", err)
	}
	defer func() { _ = rows.Close() }()

	created := dResponse.Series[int64]{Name: "billing.bill.created.per.minute", Unit: "{bill}"}
	for rows.Next() {
		var minute time.Time
		var total int64
		if err := rows.Scan(&minute, &total); err != nil {
			return dResponse.Metrics{}, fmt.Errorf("чтение числа счетов за минуту: %w", err)
		}
		created.Add(minute, total)
	}
	if err := rows.Err(); err != nil {
		return dResponse.Metrics{}, fmt.Errorf("получение поминутных итогов по счетам: %w", err)
	}
	return dResponse.Metrics{Integers: []dResponse.Series[int64]{created}}, nil
}
