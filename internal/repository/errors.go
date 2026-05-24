package repository

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

// Доменные ошибки. Transport-слой смотрит через errors.Is и мапит в HTTP-коды.
var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")           // 409
	ErrCycle        = errors.New("would create cycle") // 409
	ErrInvalidInput = errors.New("invalid input")      // 400
)

// https://www.postgresql.org/docs/current/errcodes-appendix.html
const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
	pgCheckViolation      = "23514"
	pgNotNullViolation    = "23502"
)

// возвращает nil если код не наш - caller разберётся как обернуть
func mapPgError(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return nil
	}
	switch pgErr.Code {
	case pgUniqueViolation:
		return fmt.Errorf("%w: %s", ErrConflict, pgErr.ConstraintName)
	case pgForeignKeyViolation, pgCheckViolation, pgNotNullViolation:
		return fmt.Errorf("%w: %s", ErrInvalidInput, pgErr.Message)
	default:
		return nil
	}
}
