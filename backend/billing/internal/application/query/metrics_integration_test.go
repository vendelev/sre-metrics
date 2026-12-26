//go:build integration

package query

import (
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	pkgOtlpApi "github.com/vendelev/sre-metrics/pkg/otlpmetrics/api"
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
		(ccm_task_type, ccm_task_status, ccm_result_code, created, completed, deleted, reference_ccm_id)
		VALUES ('PRINT_CHECK', '2', 0, $1, $1, false, 1),
		       ('PRINT_CHECK', '2', 0, $1, $1, true, 1),
		       ('PRINT_CHECK', '2', 0, $1, $2, false, 37),
		       ('PRINT_CHECK', '2', 0, $2, $3, false, 1),
		       ('PRINT_CHECK', '2', 0, $2, $3, false, 37),
		       ('PRINT_CHECK', '2', 1, $4, $1, false, 1),
		       ('PRINT_CHECK', '2', 1, $1, $3, false, 1),
		       ('PRINT_CHECK', '1', 0, $4, $1, false, 37),
		       ('PRINT_CHECK', '1', 1, $4, $1, false, 37),
		       ('PRINT_CHECK', '0', 0, $4, $1, false, 37),
		       ('PRINT_CHECK', '2', 0, $4, $4, false, 1),
		       ('PRINT_CHECK', '0', NULL, $1, NULL, false, NULL),
		       ('OTHER', '2', 0, $1, $1, false, 3),
		       ('PRINT_CHECK', '2', 0, $5, $5, false, 4)`,
		start,
		start.Add(time.Minute-time.Microsecond),
		start.Add(2*time.Minute),
		start.Add(-time.Second),
		end,
	)
	if err != nil {
		t.Fatal(err)
	}
	const duration = "billing.ccm.print.task.duration.per.minute"
	const createdByDevice = "billing.ccm.print.task.created.by.device.per.minute"
	deviceIDs := []int64{1, 37, 1, 37, 1, 37}
	checkSeries := func(metrics pkgOtlpApi.Metrics, want map[string][]int64) {
		t.Helper()
		for _, series := range metrics.Integers {
			values, exists := want[series.Name]
			unit := "{task}"
			if series.Name == duration {
				unit = "s"
			}
			if !exists || len(series.Points) != len(values) || series.Unit != unit {
				t.Fatalf("неожиданная серия: %+v", series)
			}
			for i, point := range series.Points {
				minute := start.Add(time.Duration(i) * time.Minute)
				if series.Name == createdByDevice {
					minute = start.Add(time.Duration(i/2) * time.Minute)
					ccmID, _ := point.Attributes.Value("ccm_id")
					if ccmID.AsInt64() != deviceIDs[i] {
						t.Fatalf("%s, точка %d: ожидалась ККТ %d, получено %+v", series.Name, i, deviceIDs[i], point)
					}
				}
				if !point.Time.Equal(minute) || point.Value != values[i] {
					t.Fatalf("%s, точка %d: %+v, ожидалось %s: %d", series.Name, i, point, minute, values[i])
				}
			}
			delete(want, series.Name)
		}
		if len(want) != 0 {
			t.Fatalf("нет серий: %v", want)
		}
	}
	creations, err := NewPrintTaskCreations(db).Fetch(t.Context(), start, end)
	if err != nil {
		t.Fatal(err)
	}
	checkSeries(creations, map[string][]int64{
		"billing.ccm.print.task.created.per.minute": {7, 0, 0},
		createdByDevice: {4, 2, 0, 0, 0, 0},
	})
	completions, err := NewPrintTaskCompletions(db).Fetch(t.Context(), start, end)
	if err != nil {
		t.Fatal(err)
	}
	checkSeries(completions, map[string][]int64{
		"billing.ccm.print.task.succeeded.per.minute": {3, 0, 2},
		"billing.ccm.print.task.failed.per.minute":    {1, 0, 1},
		duration: {60, 0, 121},
	})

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

	minute := start.Add(-48 * time.Hour)
	windowStart := minute.Add(time.Minute - 24*time.Hour)
	_, err = db.ExecContext(t.Context(), `
		INSERT INTO cash_control_machine_task (ccm_task_type, ccm_task_status, created, reference_ccm_id)
		VALUES ('PRINT_CHECK', '0', $1::timestamptz - interval '1 microsecond', 5),
		       ('PRINT_CHECK', '0', $1::timestamptz, 6),
		       ('PRINT_CHECK', '0', $1::timestamptz + interval '1 microsecond', 7)`, windowStart)
	if err != nil {
		t.Fatal(err)
	}
	creations, err = NewPrintTaskCreations(db).Fetch(t.Context(), minute, minute.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	for _, series := range creations.Integers {
		if series.Name != createdByDevice {
			continue
		}
		if len(series.Points) != 2 {
			t.Fatalf("ожидались две ККТ на границе 24 часов: %v", series.Points)
		}
		for i, point := range series.Points {
			ccmID, _ := point.Attributes.Value("ccm_id")
			if ccmID.AsInt64() != int64(i+6) || point.Value != 0 || !point.Time.Equal(minute) {
				t.Fatalf("неверная точка ККТ на границе 24 часов: %+v", point)
			}
		}
		return
	}
	t.Fatal("нет разбивки по ККТ на границе 24 часов")
}
