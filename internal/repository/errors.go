package repository

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
)

// ошибки
var (
	// ErrNotFound — сущность не найдена.
	ErrNotFound = errors.New("not found")

	// ErrConflict — конфликт уникальности или бизнес-правила.
	// Маппится в 409 Conflict.
	ErrConflict = errors.New("conflict")

	// ErrCycle — попытка создать цикл в дереве.
	// По смыслу подмножество Conflict, но в логах удобнее различать.
	ErrCycle = errors.New("would create cycle")

	// ErrInvalidInput — невалидные данные (нарушение CHECK, FK, NOT NULL и т.п.).
	// Маппится в 400 Bad Request.
	ErrInvalidInput = errors.New("invalid input")
)

// список: https://www.postgresql.org/docs/current/errcodes-appendix.html
const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
	pgCheckViolation      = "23514"
	pgNotNullViolation    = "23502"
)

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
