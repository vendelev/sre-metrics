// Package bootstrap собирает и запускает модуль billing.
package bootstrap

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/vendelev/sre-metrics/billing/config"
	aQuery "github.com/vendelev/sre-metrics/billing/internal/application/query"
	aUsecase "github.com/vendelev/sre-metrics/billing/internal/application/usecase"
	iOtel "github.com/vendelev/sre-metrics/billing/internal/infrastructure/otel"
	pConsole "github.com/vendelev/sre-metrics/billing/internal/presentation/console"
	pkgClock "github.com/vendelev/sre-metrics/pkg/clock"
)

// Run запускает сбор до отмены контекста и закрывает пул соединений.
func Run(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	dbConfig, err := pgx.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("некорректная настройка BILLING_DATABASE_URL")
	}
	db := stdlib.OpenDB(*dbConfig)
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			logger.Error("не удалось закрыть соединения с базой")
		}
	}()
	recorder, err := iOtel.NewRecorder(ctx)
	if err != nil {
		return err
	}
	collect := aUsecase.NewCollect(aQuery.NewTotals(db), recorder, pkgClock.RealTime{})
	poller := pConsole.NewPoller(collect, cfg.PollInterval, cfg.QueryTimeout, logger)
	poller.Run(ctx)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	return recorder.Shutdown(shutdownCtx)
}
