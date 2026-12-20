// Package response содержит результат чтения итогов задач.
package response

import "time"

// Totals содержит итоги за минуту, начинающуюся в Minute.
type Totals struct {
	Minute          time.Time
	Created         int64
	Succeeded       int64
	DurationSeconds float64
	Failed          int64
}
