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
	iOtel "github.com/vendelev/sre-metrics/billing/internal/infrastructure/otel"
	pConsole "github.com/vendelev/sre-metrics/billing/internal/presentation/console"
	"go.uber.org/dig"

	"github.com/vendelev/sre-metrics/billing/config"
	aQuery "github.com/vendelev/sre-metrics/billing/internal/application/query"
	aUsecase "github.com/vendelev/sre-metrics/billing/internal/application/usecase"
	dContract "github.com/vendelev/sre-metrics/billing/internal/domain/contract"
	pkgClock "github.com/vendelev/sre-metrics/pkg/clock"
)

// Provide регистрирует компоненты модуля в контейнере приложения.
// Приложение получает Shutdown до сборки App, чтобы закрыть ресурсы при ошибке сборки.
func Provide(ctx context.Context, container *dig.Container) error {
	return errors.Join(
		container.Provide(openResources),
		container.Provide(aQuery.NewPrintTasks, dig.As(new(dContract.MinuteSource)), dig.Group("minute-sources")),
		container.Provide(aQuery.NewBills, dig.As(new(dContract.MinuteSource)), dig.Group("minute-sources")),
		container.Provide(aQuery.NewPrintQueue, dig.As(new(dContract.Snapshot)), dig.Group("snapshot")),
		container.Provide(newCollector),
		container.Provide(newPoller),
		container.Provide(newApp),
	)
}

// Shutdown освобождает ресурсы, открытые модулем.
type Shutdown func(context.Context) error

func openResources(
	ctx context.Context,
	cfg config.Config,
	logger *slog.Logger,
) (*sql.DB, dContract.Recorder, Shutdown, error) {
	dbConfig, err := pgx.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("некорректная настройка BILLING_DATABASE_URL")
	}
	db := stdlib.OpenDB(*dbConfig)
	recorder, err := iOtel.NewRecorder(ctx)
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
	if err := db.Close(); err != nil {
		logger.Error("не удалось закрыть соединения с базой")
	}
}

type collectParams struct {
	dig.In

	Snapshots []dContract.Snapshot     `group:"snapshot"`
	Sources   []dContract.MinuteSource `group:"minute-sources"`
}

func newCollector(r dContract.Recorder, c pkgClock.Clock, p collectParams, l *slog.Logger) *aUsecase.Collector {
	return aUsecase.NewCollector(r, c, p.Snapshots, p.Sources, l)
}

func newPoller(cfg config.Config, collect *aUsecase.Collector) *pConsole.Poller {
	return pConsole.NewPoller(collect, cfg.PollInterval, cfg.QueryTimeout)
}

// App запускает периодический сбор метрик.
type App struct {
	poller *pConsole.Poller
}

// Run выполняет опрос до отмены контекста.
func (m *App) Run(ctx context.Context) {
	m.poller.Run(ctx)
}

func newApp(poller *pConsole.Poller) *App {
	return &App{poller: poller}
}
