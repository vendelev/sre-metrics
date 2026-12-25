// Команда billing запускает сбор итогов задач печати.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/vendelev/sre-metrics/cmd/billing/bootstrap"
)

func main() {
	os.Exit(run())
}

func run() int {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := bootstrap.Run(ctx, logger); err != nil {
		logger.Error("сборщик billing завершился с ошибкой", "error", err)
		return 1
	}
	return 0
}
