// Package bootstrap собирает модуль billing и управляет его подключением к PostgreSQL и экспортом метрик.
package bootstrap

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"go.uber.org/dig"

	"github.com/vendelev/sre-metrics/billing/config"
	aQuery "github.com/vendelev/sre-metrics/billing/internal/application/query"
	pkgClock "github.com/vendelev/sre-metrics/pkg/clock"
	pkgMetricpoll "github.com/vendelev/sre-metrics/pkg/metricpoll"
	pkgOtlpApi "github.com/vendelev/sre-metrics/pkg/otlpmetrics/api"
	pkgOtlpBootstrap "github.com/vendelev/sre-metrics/pkg/otlpmetrics/bootstrap"
)

// Shutdown освобождает ресурсы, открытые модулем.
type Shutdown func(context.Context) error

// collectParams настройки для Dig Container
type collectParams struct {
	dig.In

	Snapshots []pkgMetricpoll.Snapshot     `group:"snapshot"`
	Sources   []pkgMetricpoll.MinuteSource `group:"minute-sources"`
}

// App приложение по периодическому сбору метрик.
type App struct {
	poller *pkgMetricpoll.Poller
}

// Run запускает получение и отправку метрик.
func (m *App) Run(ctx context.Context) {
	m.poller.Run(ctx)
}

// Provide регистрирует компоненты модуля в контейнере приложения.
// Приложение получает Shutdown до сборки App, чтобы закрыть ресурсы при ошибке сборки.
func Provide(ctx context.Context, container *dig.Container) error {
	return errors.Join(
		container.Provide(
			func(cfg config.Config, logger *slog.Logger) (*sql.DB, pkgOtlpApi.BatchExporter, Shutdown, error) {
				return openResources(ctx, cfg, logger)
			},
		),
		container.Provide(
			aQuery.NewPrintTaskCreations,
			dig.As(new(pkgMetricpoll.MinuteSource)),
			dig.Group("minute-sources"),
		),
		container.Provide(
			aQuery.NewPrintTaskCompletions,
			dig.As(new(pkgMetricpoll.MinuteSource)),
			dig.Group("minute-sources"),
		),
		container.Provide(aQuery.NewBills, dig.As(new(pkgMetricpoll.MinuteSource)), dig.Group("minute-sources")),
		container.Provide(aQuery.NewPrintTaskQueue, dig.As(new(pkgMetricpoll.Snapshot)), dig.Group("snapshot")),
		container.Provide(newCollector),
		container.Provide(newPoller),
		container.Provide(newApp),
	)
}

func openResources(
	ctx context.Context,
	cfg config.Config,
	logger *slog.Logger,
) (*sql.DB, pkgOtlpApi.BatchExporter, Shutdown, error) {
	dbConfig, err := pgx.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("некорректная настройка BILLING_DATABASE_URL")
	}

	db := stdlib.OpenDB(*dbConfig)

	recorder, err := pkgOtlpBootstrap.NewBatchExporter(ctx, "billing")
	if err != nil {
		closeDatabase(db, logger)
		return nil, nil, nil, err
	}

	shutdown := func(ctx context.Context) error {
		defer closeDatabase(db, logger)
		return recorder.Shutdown(ctx)
	}

	return db, recorder, shutdown, nil
}

func closeDatabase(db *sql.DB, logger *slog.Logger) {
	err := db.Close()

	if err != nil {
		logger.Error("не удалось закрыть соединения с базой")
	}
}

func newCollector(
	exporter pkgOtlpApi.BatchExporter,
	clock pkgClock.Clock,
	params collectParams,
	logger *slog.Logger,
) *pkgMetricpoll.Collector {
	return pkgMetricpoll.NewCollector(exporter.Export, clock, params.Snapshots, params.Sources, logger)
}

func newPoller(cfg config.Config, collector *pkgMetricpoll.Collector) *pkgMetricpoll.Poller {
	return pkgMetricpoll.NewPoller(collector, cfg.PollInterval, cfg.QueryTimeout)
}

func newApp(poller *pkgMetricpoll.Poller) *App {
	return &App{poller: poller}
}
