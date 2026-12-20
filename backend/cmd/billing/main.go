// Команда billing запускает сбор итогов задач печати.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	billingBootstrap "github.com/vendelev/sre-metrics/billing/bootstrap"
	"github.com/vendelev/sre-metrics/billing/config"
)

func main() {
	os.Exit(run())
}

func run() int {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("ошибка конфигурации", "error", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := billingBootstrap.Run(ctx, cfg, logger); err != nil {
		logger.Error("сборщик billing завершился с ошибкой", "error", err)
		return 1
	}
	return 0
}
