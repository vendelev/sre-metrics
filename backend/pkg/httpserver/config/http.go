package config

import (
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/go-playground/validator/v10"

	pkgConfigcheck "github.com/vendelev/sre-metrics/pkg/configcheck"
)

// HTTP содержит параметры net/http Server. Формат адреса проверяется при
// открытии listener. Компонент ожидает значения, проверенные Validate.
type HTTP struct {
	Addr              string        `env:"CORE_HTTP_LISTEN_ADDR"`
	ReadHeaderTimeout time.Duration `env:"CORE_HTTP_READ_HEADER_TIMEOUT" validate:"gt=0,ltefield=ReadTimeout"`
	ReadTimeout       time.Duration `env:"CORE_HTTP_READ_TIMEOUT"        validate:"gt=0"`
	WriteTimeout      time.Duration `env:"CORE_HTTP_WRITE_TIMEOUT"       validate:"gt=0"`
	IdleTimeout       time.Duration `env:"CORE_HTTP_IDLE_TIMEOUT"        validate:"gt=0"`
}

// Default возвращает стартовые настройки: listener :8080 и тайм-ауты
// net/http по умолчанию контракта.
func Default() HTTP {
	return HTTP{
		Addr:              ":8080",
		ReadHeaderTimeout: time.Second,
		ReadTimeout:       2 * time.Second,
		WriteTimeout:      2 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
}

// Load читает настройки HTTP из окружения. Стандартные OTEL_* читает сам SDK.
func Load() (HTTP, error) {
	cfg := Default()
	if err := env.Parse(&cfg); err != nil {
		return HTTP{}, fmt.Errorf("загрузка конфигурации core: %w", parseErrors(err))
	}
	if err := cfg.Validate(); err != nil {
		return HTTP{}, err
	}
	return cfg, nil
}

// Validate проверяет также настройки, созданные непосредственно в Go, без чтения env.
func (c *HTTP) Validate() error {
	// Тайм-ауты должны быть положительными до сравнения между собой.
	return pkgConfigcheck.FirstError(c, "gt", validationError)
}

func validationError(issue validator.FieldError) error {
	name := envName(issue.StructField())
	switch issue.Tag() {
	case "gt":
		return fmt.Errorf("%s: значение должно быть положительным", name)
	case "ltefield":
		return fmt.Errorf("%s: значение не должно превышать %s", name, envName(issue.Param()))
	default:
		return fmt.Errorf("%s: некорректное значение", name)
	}
}

// parseErrors сохраняет список проблемных настроек без исходных значений из ошибок env.
func parseErrors(err error) error {
	items := []error{err}
	if aggregate, ok := errors.AsType[env.AggregateError](err); ok {
		items = aggregate.Errors
	}
	var result []error
	for _, item := range items {
		if parseErr, ok := errors.AsType[env.ParseError](item); ok {
			result = append(result, fmt.Errorf("%s: некорректный формат значения типа %s",
				envName(parseErr.Name), parseErr.Type))
		} else {
			result = append(result, fmt.Errorf("некорректное описание настройки env"))
		}
	}
	return errors.Join(result...)
}

// envName берёт имя настройки из тега; при отсутствии поля или тега сохраняет Go-имя для диагностики.
func envName(name string) string {
	field, ok := reflect.TypeFor[HTTP]().FieldByName(name)
	if !ok {
		return name
	}
	if value := field.Tag.Get("env"); value != "" {
		return value
	}
	return name
}
