// Package contract определяет границы модуля billing.
package contract

import (
	"context"

	dResponse "github.com/vendelev/sre-metrics/billing/internal/domain/response"
)

// Recorder передаёт поминутные итоги в хронологическом порядке.
type Recorder interface {
	Record(context.Context, []dResponse.Totals) error
}
