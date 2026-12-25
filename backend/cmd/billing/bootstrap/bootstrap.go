// Package bootstrap собирает и запускает приложение billing.
package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"go.uber.org/dig"

	billingBootstrap "github.com/vendelev/sre-metrics/billing/bootstrap"
	billingConfig "github.com/vendelev/sre-metrics/billing/config"
	appconfig "github.com/vendelev/sre-metrics/cmd/billing/config"
	pkgClock "github.com/vendelev/sre-metrics/pkg/clock"
)

// Run загружает настройки, собирает приложение и запускает опрос до отмены контекста.
func Run(ctx context.Context, logger *slog.Logger) (err error) {
	moduleCfg, err := billingConfig.Load()
	if err != nil {
		return fmt.Errorf("ошибка конфигурации: %w", err)
	}
	processCfg, err := appconfig.Load()
	if err != nil {
		return fmt.Errorf("ошибка конфигурации: %w", err)
	}

	container := dig.New()
	err = errors.Join(
		container.Provide(func() billingConfig.Config { return moduleCfg }),
		container.Provide(func() *slog.Logger { return logger }),
		container.Provide(func() pkgClock.Clock { return pkgClock.RealTime{} }),
		billingBootstrap.Provide(ctx, container),
	)
	if err != nil {
		return fmt.Errorf("регистрация зависимостей billing: %w", err)
	}

	var shutdown billingBootstrap.Shutdown
	err = container.Invoke(func(stop billingBootstrap.Shutdown) { shutdown = stop })
	if err != nil {
		return fmt.Errorf("подготовка ресурсов billing: %w", err)
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), processCfg.ShutdownTimeout)
		defer cancel()
		err = errors.Join(err, shutdown(shutdownCtx))
	}()

	var app *billingBootstrap.App
	err = container.Invoke(func(m *billingBootstrap.App) { app = m })
	if err != nil {
		return fmt.Errorf("сборка зависимостей billing: %w", err)
	}
	app.Run(ctx)

	return nil
}
