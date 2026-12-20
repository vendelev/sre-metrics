// Package config загружает настройки сборщика billing.
package config

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// Config содержит настройки подключения и жизненного цикла сборщика.
type Config struct {
	DatabaseURL     string
	PollInterval    time.Duration
	QueryTimeout    time.Duration
	ShutdownTimeout time.Duration
}

// Load читает и проверяет настройки окружения без раскрытия их значений в ошибках.
func Load() (Config, error) {
	cfg := Config{DatabaseURL: os.Getenv("BILLING_DATABASE_URL")}
	if strings.TrimSpace(cfg.DatabaseURL) == "" {
		return Config{}, fmt.Errorf("BILLING_DATABASE_URL: требуется адрес базы данных")
	}
	var err error
	if cfg.PollInterval, err = duration("BILLING_POLL_INTERVAL", time.Minute); err != nil {
		return Config{}, err
	}
	if cfg.QueryTimeout, err = duration("BILLING_QUERY_TIMEOUT", 10*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.ShutdownTimeout, err = duration("BILLING_SHUTDOWN_TIMEOUT", 10*time.Second); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func duration(name string, fallback time.Duration) (time.Duration, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	result, err := time.ParseDuration(value)
	if err != nil || result <= 0 {
		return 0, fmt.Errorf("%s: требуется положительная длительность с единицей", name)
	}
	return result, nil
}
