package httpx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"
)

// ----------------------------------------------------------------------------
// Context keys
// ----------------------------------------------------------------------------

type ctxLoggerKey struct{}
type ctxRequestIDKey struct{}

func loggerFromCtx(ctx context.Context) *slog.Logger {
	if l, ok := ctx.Value(ctxLoggerKey{}).(*slog.Logger); ok {
		return l
	}
	return slog.Default()
}

func requestIDFromCtx(ctx context.Context) string {
	if id, ok := ctx.Value(ctxRequestIDKey{}).(string); ok {
		return id
	}
	return ""
}

// ----------------------------------------------------------------------------
// statusWriter — захватывает HTTP-статус для логирования
// ----------------------------------------------------------------------------

type statusWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func (w *statusWriter) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(p)
	w.bytes += n
	return n, err
}

// ----------------------------------------------------------------------------
// Middleware
// ----------------------------------------------------------------------------

// recoverMiddleware ловит panic, логирует stack trace, возвращает 500.
// Внешний middleware — чтобы перехватывать panic из всех остальных слоёв.
func recoverMiddleware(base *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					l := loggerFromCtx(r.Context())
					if l == slog.Default() {
						l = base
					}
					l.Error("panic recovered",
						slog.Any("panic", rec),
						slog.String("stack", string(debug.Stack())),
					)
					// Если уже что-то писали — не сможем поменять статус, но хотя бы залогируем.
					writeJSON(w, http.StatusInternalServerError, ErrorResponse{
						Error: ErrorDetail{Code: codeInternalError, Message: "internal server error"},
					})
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// loggerMiddleware:
//   - генерирует/принимает X-Request-Id
//   - кладёт логгер с request_id в контекст (доступен через loggerFromCtx)
//   - логирует request/response с длительностью и статусом
func loggerMiddleware(base *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			reqID := r.Header.Get("X-Request-Id")
			if reqID == "" {
				reqID = newRequestID()
			}
			w.Header().Set("X-Request-Id", reqID)

			l := base.With(
				slog.String("request_id", reqID),
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
			)

			ctx := context.WithValue(r.Context(), ctxLoggerKey{}, l)
			ctx = context.WithValue(ctx, ctxRequestIDKey{}, reqID)

			sw := &statusWriter{ResponseWriter: w}
			next.ServeHTTP(sw, r.WithContext(ctx))

			l.Info("request completed",
				slog.Int("status", sw.status),
				slog.Int("bytes", sw.bytes),
				slog.Duration("duration", time.Since(start)),
			)
		})
	}
}

// bodyLimitMiddleware ограничивает размер тела запроса.
// Без неё клиент может прислать гигабайтный body и съесть всю память.
func bodyLimitMiddleware(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			next.ServeHTTP(w, r)
		})
	}
}

// newRequestID — 16-символьный hex (8 байт энтропии).
// Не UUID, чтобы не тянуть зависимость; для трейсинга в логах достаточно.
func newRequestID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
