//go:build integration

package query

import (
	"database/sql"
	"math"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestTotalsPostgres(t *testing.T) {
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
	_, err = db.ExecContext(t.Context(), `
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
		start, start.Add(time.Minute-time.Microsecond), start.Add(2*time.Minute), start.Add(-time.Second), end)
	if err != nil {
		t.Fatal(err)
	}
	got, err := NewTotals(db).Fetch(t.Context(), start, end)
	if err != nil || len(got) != 3 {
		t.Fatalf("итоги: %+v, ошибка %v", got, err)
	}
	for i, want := range [][3]int64{{6, 3, 1}, {0, 0, 0}, {0, 2, 1}} {
		if !got[i].Minute.Equal(start.Add(time.Duration(i)*time.Minute)) ||
			got[i].Created != want[0] || got[i].Succeeded != want[1] || got[i].Failed != want[2] {
			t.Fatalf("минута %d: %+v, ожидалось %v", i, got[i], want)
		}
	}
	for i, want := range []float64{59.999999, 0, 120.000002} {
		if math.Abs(got[i].DurationSeconds-want) > 0.0000001 {
			t.Fatalf("длительность за минуту %d: %v, ожидалось %v", i, got[i].DurationSeconds, want)
		}
	}
}
