package config

import (
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    time.Duration
		wantErr bool
	}{
		{name: "значение по умолчанию", want: 10 * time.Second},
		{name: "явный тайм-аут", value: "500ms", want: 500 * time.Millisecond},
		{name: "нулевой тайм-аут", value: "0s", wantErr: true},
		{name: "отрицательный тайм-аут", value: "-1s", wantErr: true},
		{name: "некорректное значение", value: "invalid-value", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("BILLING_SHUTDOWN_TIMEOUT", tt.value)
			cfg, err := Load()
			if tt.wantErr {
				const want = "BILLING_SHUTDOWN_TIMEOUT: требуется положительная длительность с единицей"
				if err == nil || err.Error() != want {
					t.Fatalf("ожидалась ошибка %q, получено: %v", want, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if cfg.ShutdownTimeout != tt.want {
				t.Fatalf("тайм-аут: получено %s, ожидалось %s", cfg.ShutdownTimeout, tt.want)
			}
		})
	}
}
