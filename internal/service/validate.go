package service

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/ilpaka/hitalent/internal/repository"
)

const (
	minNameLen = 1
	maxNameLen = 200
)

// validateName тримит пробелы и проверяет длину поля.
func validateName(field, raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(trimmed)
	if n < minNameLen {
		return "", fmt.Errorf("%w: %s must not be empty", repository.ErrInvalidInput, field)
	}
	if n > maxNameLen {
		return "", fmt.Errorf("%w: %s must not exceed %d characters", repository.ErrInvalidInput, field, maxNameLen)
	}
	return trimmed, nil
}
