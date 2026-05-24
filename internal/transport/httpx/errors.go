package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/ilpaka/hitalent/internal/repository"
)

// ErrorResponse — JSON-форма ошибки.
//
//	{"error": {"code": "...", "message": "..."}}
type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// HTTP-коды для кодов в JSON.
const (
	codeNotFound      = "not_found"
	codeConflict      = "conflict"
	codeCycle         = "cycle_detected"
	codeInvalidInput  = "invalid_input"
	codeInternalError = "internal_error"
	codeBadRequest    = "bad_request"
)

// writeError мапит доменную ошибку в HTTP-статус и пишет JSON-ответ.
//
// Для 5xx логируется детальная ошибка (с цепочкой через %w), но клиенту
// отдаём только generic сообщение, чтобы не светить внутреннюю кухню.
func writeError(w http.ResponseWriter, r *http.Request, err error) {
	status, code, msg := classify(err)

	if status >= 500 {
		loggerFromCtx(r.Context()).Error("request failed",
			slog.Int("status", status),
			slog.String("err", err.Error()),
		)
	}

	writeJSON(w, status, ErrorResponse{Error: ErrorDetail{Code: code, Message: msg}})
}

func classify(err error) (status int, code, msg string) {
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return http.StatusNotFound, codeNotFound, "resource not found"
	case errors.Is(err, repository.ErrCycle):
		return http.StatusConflict, codeCycle, err.Error()
	case errors.Is(err, repository.ErrConflict):
		return http.StatusConflict, codeConflict, err.Error()
	case errors.Is(err, repository.ErrInvalidInput):
		return http.StatusBadRequest, codeInvalidInput, err.Error()
	case errors.Is(err, context.Canceled):
		// клиент закрыл соединение — стандартный HTTP кода нет, 499 (nginx) — нестандарт
		return 499, codeBadRequest, "client closed request"
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout, codeBadRequest, "request timeout"
	default:
		return http.StatusInternalServerError, codeInternalError, "internal server error"
	}
}

// writeJSON — единый helper для записи JSON-ответа.
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

// writeNoContent — 204 без тела.
func writeNoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}

// badRequest — короткий хелпер для возврата 400 с произвольным сообщением.
func badRequest(w http.ResponseWriter, msg string) {
	writeJSON(w, http.StatusBadRequest, ErrorResponse{
		Error: ErrorDetail{Code: codeBadRequest, Message: msg},
	})
}
