package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoad(t *testing.T) {
	t.Setenv("BILLING_DATABASE_URL", "postgres://example")
	t.Setenv("BILLING_POLL_INTERVAL", "")
	t.Setenv("BILLING_QUERY_TIMEOUT", "")
	t.Setenv("BILLING_SHUTDOWN_TIMEOUT", "некорректное значение настройки приложения")
	cfg, err := Load()
	if err != nil || cfg.PollInterval != time.Minute || cfg.QueryTimeout != 10*time.Second {
		t.Fatalf("настройки по умолчанию: %+v, %v", cfg, err)
	}
	t.Setenv("BILLING_POLL_INTERVAL", "2s")
	cfg, err = Load()
	if err != nil || cfg.PollInterval != 2*time.Second {
		t.Fatalf("настройка интервала: %+v, %v", cfg, err)
	}
	t.Setenv("BILLING_QUERY_TIMEOUT", "secret-invalid")
	_, err = Load()
	if err == nil || strings.Contains(err.Error(), "secret-invalid") {
		t.Fatalf("ошибка должна скрывать значение: %v", err)
	}
	t.Setenv("BILLING_QUERY_TIMEOUT", "0s")
	if _, err := Load(); err == nil {
		t.Fatal("нулевой тайм-аут принят")
	}
	t.Setenv("BILLING_DATABASE_URL", " ")
	if _, err := Load(); err == nil {
		t.Fatal("пустой адрес принят")
	}
}
