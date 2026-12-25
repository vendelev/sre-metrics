//go:build integration

package query

import (
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestMetricsPostgres(t *testing.T) {
	url := os.Getenv("BILLING_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("BILLING_TEST_DATABASE_URL не задан")
	}
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}()
	db.SetMaxOpenConns(1)
	if _, err = db.ExecContext(t.Context(), `CREATE TEMP TABLE cash_control_machine_task
		(LIKE public.cash_control_machine_task INCLUDING DEFAULTS)`); err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 20, 17, 27, 0, 0, time.UTC)
	end := start.Add(3 * time.Minute)
	_, err = db.ExecContext(
		t.Context(),
		`
		INSERT INTO cash_control_machine_task
		(ccm_task_type, ccm_task_status, ccm_result_code, created, completed, deleted)
		VALUES ('PRINT_CHECK', '2', 0, $1, $1, false),
		       ('PRINT_CHECK', '2', 0, $1, $1, true),
		       ('PRINT_CHECK', '2', 0, $1, $2, false),
		       ('PRINT_CHECK', '2', 0, $2, $3, false),
		       ('PRINT_CHECK', '2', 0, $2, $3, false),
		       ('PRINT_CHECK', '2', 1, $4, $1, false),
		       ('PRINT_CHECK', '2', 1, $1, $3, false),
		       ('PRINT_CHECK', '1', 0, $4, $1, false),
		       ('PRINT_CHECK', '1', 1, $4, $1, false),
		       ('PRINT_CHECK', '0', 0, $4, $1, false),
		       ('PRINT_CHECK', '2', 0, $4, NULL, false),
		       ('OTHER', '2', 0, $1, $1, false),
		       ('PRINT_CHECK', '2', 0, $5, $5, false)`,
		start,
		start.Add(time.Minute-time.Microsecond),
		start.Add(2*time.Minute),
		start.Add(-time.Second),
		end.Add(3*time.Minute),
	)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(t.Context(), `
		INSERT INTO cash_control_machine_task
			(ccm_task_type, ccm_task_status, created, reference_ccm_id, deleted)
		SELECT 'PRINT_CHECK', '0', $1::timestamptz, n % 10, true FROM generate_series(1,20) n
		UNION ALL SELECT 'PRINT_CHECK', '1', $2, 1, false FROM generate_series(1,20)
		UNION ALL SELECT 'PRINT_CHECK', '0', $3, CASE WHEN n = 1 THEN 1 END, false FROM generate_series(1,4) n`,
		end, end.Add(time.Minute), end.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	tasks, err := NewPrintTasks(db).Fetch(t.Context(), start, end.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	const duration = "billing.ccm.print.task.duration.per.minute"
	want := map[string][]int64{
		duration: {60, 0, 121, 0, 0, 0},
		"billing.ccm.print.task.created.per.minute":        {6, 0, 0, 20, 20, 4},
		"billing.ccm.print.task.succeeded.per.minute":      {3, 0, 2, 0, 0, 0},
		"billing.ccm.print.task.failed.per.minute":         {1, 0, 1, 0, 0, 0},
		"billing.ccm.print.task.max.per.device.per.minute": {0, 0, 0, 2, 20, 1},
	}
	for _, series := range tasks.Integers {
		values := want[series.Name]
		unit := "{task}"
		if series.Name == duration {
			unit = "s"
		}
		if len(series.Points) != len(values) || series.Unit != unit {
			t.Fatalf("неожиданная серия: %+v", series)
		}
		for i, point := range series.Points {
			if !point.Time.Equal(start.Add(time.Duration(i)*time.Minute)) || point.Value != values[i] {
				t.Fatalf("%s, минута %d: %+v, ожидалось %d", series.Name, i, point, values[i])
			}
		}
		delete(want, series.Name)
	}
	if len(want) != 0 {
		t.Fatalf("нет серий: %v", want)
	}

	if _, err := db.ExecContext(t.Context(), `CREATE TEMP TABLE person_bill (LIKE public.person_bill)`); err != nil {
		t.Fatal(err)
	}
	_, err = db.ExecContext(t.Context(), `INSERT INTO person_bill (created, deleted, is_deleted)
		VALUES ($1,false,false), ($1,true,false), ($1,false,true), ($1,false,false), ($2,false,false)`, start, end)
	if err != nil {
		t.Fatal(err)
	}
	bills, err := NewBills(db).Fetch(t.Context(), start, end)
	if err != nil {
		t.Fatal(err)
	}
	points := bills.Integers[0].Points
	if len(points) != 3 || points[0].Value != 2 || points[1].Value != 0 || points[2].Value != 0 {
		t.Fatalf("неверное количество счетов: %v", points)
	}
}
