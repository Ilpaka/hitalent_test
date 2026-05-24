package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/ilpaka/hitalent/internal/repository"
)

// {"error": {"code": "...", "message": "..."}}
type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

const (
	codeNotFound      = "not_found"
	codeConflict      = "conflict"
	codeCycle         = "cycle_detected"
	codeInvalidInput  = "invalid_input"
	codeInternalError = "internal_error"
	codeBadRequest    = "bad_request"
)

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	status, code, msg := classify(err)

	// 5xx логируем детально, клиенту светим только generic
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
		// 499 - nginx-style, в стандарте нет, но никто другой не подходит
		return 499, codeBadRequest, "client closed request"
	case errors.Is(err, context.DeadlineExceeded):
		return http.StatusGatewayTimeout, codeBadRequest, "request timeout"
	default:
		return http.StatusInternalServerError, codeInternalError, "internal server error"
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	_ = json.NewEncoder(w).Encode(v)
}

func writeNoContent(w http.ResponseWriter) {
	w.WriteHeader(http.StatusNoContent)
}

func badRequest(w http.ResponseWriter, msg string) {
	writeJSON(w, http.StatusBadRequest, ErrorResponse{
		Error: ErrorDetail{Code: codeBadRequest, Message: msg},
	})
}
