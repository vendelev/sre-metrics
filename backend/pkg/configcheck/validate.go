// Package configcheck связывает проверки тегов с диагностикой конфигурации.
package configcheck

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/go-playground/validator/v10"
)

var configValidator = sync.OnceValues(func() (*validator.Validate, error) {
	v := validator.New(validator.WithRequiredStructEnabled())
	// В отличие от NotBlank, не считаем управляющие символы \x1c–\x1f пробелами.
	err := v.RegisterValidation("trimmed_not_empty", func(field validator.FieldLevel) bool {
		return strings.TrimSpace(field.Field().String()) != ""
	})
	if err != nil {
		return nil, fmt.Errorf("регистрация проверки пути в конфигурации: %w", err)
	}
	return v, nil
})

// FirstError возвращает первую ошибку конфигурации, отдавая приоритет preferredTag,
// если он задан. format формирует безопасную диагностику без значения поля.
func FirstError(settings any, preferredTag string, format func(validator.FieldError) error) error {
	v, err := configValidator()
	if err != nil {
		return err
	}
	err = v.Struct(settings)
	if err == nil {
		return nil
	}
	issues, ok := errors.AsType[validator.ValidationErrors](err)
	if !ok || len(issues) == 0 {
		return errors.New("некорректная структура конфигурации")
	}
	if preferredTag != "" {
		for _, issue := range issues {
			if issue.Tag() == preferredTag {
				return format(issue)
			}
		}
	}
	return format(issues[0])
}
