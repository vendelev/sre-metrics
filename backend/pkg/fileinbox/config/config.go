// Package config задаёт настройки файлового входа.
package config

import (
	"errors"
	"time"

	"github.com/go-playground/validator/v10"

	pkgConfigcheck "github.com/vendelev/sre-metrics/pkg/configcheck"
)

// Config задаёт каталог и границы обработки файлового входа.
type Config struct {
	// Dir — непустой путь единственного каталога. Разрешения нового каталога ограничивает umask.
	Dir string `validate:"trimmed_not_empty"`
	// ScanInterval задаёт период сканирования независимо от уведомлений.
	ScanInterval time.Duration `validate:"gt=0"`
	// MaxFilesPerScan ограничивает число файлов, выбранных для обработки на один проход.
	MaxFilesPerScan int `validate:"gt=0"`
	// MaxFileBytes задаёт максимальный допустимый размер файла включительно.
	MaxFileBytes int64 `validate:"gt=0"`
	// MaxAttempts ограничивает ошибки чтения и отдельно попытки удаления одной публикации.
	MaxAttempts int `validate:"gt=0"`
}

// Validate проверяет настройки перед сборкой файлового входа.
func (c Config) Validate() error {
	return pkgConfigcheck.FirstError(&c, "", validationError)
}

func validationError(issue validator.FieldError) error {
	switch issue.StructField() {
	case "Dir":
		return errors.New("не задан каталог файлового входа")
	case "ScanInterval":
		return errors.New("интервал сканирования должен быть положительным")
	case "MaxFilesPerScan":
		return errors.New("лимит файлов за сканирование должен быть положительным")
	case "MaxFileBytes":
		return errors.New("лимит размера файла должен быть положительным")
	case "MaxAttempts":
		return errors.New("лимит попыток должен быть положительным")
	default:
		return errors.New("некорректное значение настройки файлового входа")
	}
}
