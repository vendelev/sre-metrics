package api

import (
	"time"

	"go.opentelemetry.io/otel/attribute"
)

// Metrics объединяет серии метрик в один пакет.
type Metrics struct {
	Integers []Series[int64]
	Floats   []Series[float64]
}

// Number задаёт допустимые типы значений метрик.
type Number interface {
	int64 | float64
}

// Series содержит значения одной метрики в хронологическом порядке.
type Series[T Number] struct {
	Name   string
	Unit   string
	Points []Point[T]
}

// Point содержит значение, время измерения и необязательные атрибуты.
type Point[T Number] struct {
	Time       time.Time
	Value      T
	Attributes attribute.Set
}

// Add добавляет очередную точку серии.
func (s *Series[T]) Add(at time.Time, value T) {
	s.Points = append(s.Points, Point[T]{Time: at, Value: value})
}
