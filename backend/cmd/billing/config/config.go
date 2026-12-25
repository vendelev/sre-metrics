// Package config загружает настройки процесса billing.
package config

import (
	"fmt"
	"os"
	"time"
)

// Config содержит бюджет остановки приложения.
type Config struct {
	ShutdownTimeout time.Duration
}

// Load читает и проверяет настройки процесса из окружения.
func Load() (Config, error) {
	const timeoutEnv = "BILLING_SHUTDOWN_TIMEOUT"
	value := os.Getenv(timeoutEnv)
	if value == "" {
		return Config{ShutdownTimeout: 10 * time.Second}, nil
	}
	timeout, err := time.ParseDuration(value)
	if err != nil || timeout <= 0 {
		return Config{}, fmt.Errorf("%s: требуется положительная длительность с единицей", timeoutEnv)
	}
	return Config{ShutdownTimeout: timeout}, nil
}
