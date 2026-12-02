package httpapi

import (
	"bufio"
	"bytes"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"kvmm/internal/handler/helpers"
	"kvmm/internal/logging"

	"go.uber.org/zap"
)

// responseLogger отслеживает статус ответа для recovery и access-лога.
type responseLogger struct {
	http.ResponseWriter
	requestID   string
	status      int
	wroteHeader bool
}

func (w *responseLogger) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.status = status
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *responseLogger) Write(data []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(data)
}

func (w *responseLogger) Flush() {
	flusher, ok := w.ResponseWriter.(http.Flusher)
	if !ok {
		return
	}
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	flusher.Flush()
}

func (w *responseLogger) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	w.status = http.StatusSwitchingProtocols
	w.wroteHeader = true
	return hijacker.Hijack()
}

func (w *responseLogger) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

// RequestID возвращает ID текущего HTTP-запроса для ответов с ошибкой.
func (w *responseLogger) RequestID() string {
	return w.requestID
}

// requestIDMiddleware присваивает запросу новый идентификатор и возвращает его клиенту.
func requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := logging.NewRequestID()
		w.Header().Set(logging.RequestIDHeader, requestID)
		next.ServeHTTP(w, r.WithContext(logging.WithRequestID(r.Context(), requestID)))
	})
}

// recoveryMiddleware превращает panic обработчика в стандартный ответ 500 и записывает причину в лог.
func recoveryMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}
			requestID := logging.RequestID(r.Context())
			logging.Logger().Error("panic recovered in HTTP handler",
				zap.Any("panic", recovered),
				zap.String("request_id", requestID),
				zap.String("method", r.Method),
				zap.String("path", r.URL.Path),
			)
			if response, ok := w.(*responseLogger); ok && response.wroteHeader {
				return
			}
			helpers.WriteError(w, http.StatusInternalServerError, "internal_error", "internal server error")
		}()
		next.ServeHTTP(w, r)
	})
}

// accessLogger записывает результат обработки запроса, его длительность и безопасное представление тела.
func accessLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedAt := time.Now()
		requestID := logging.RequestID(r.Context())
		response := &responseLogger{ResponseWriter: w, requestID: requestID, status: http.StatusOK}
		requestBody := readRequestBodyForLog(r)

		defer logRequestCompletion(response, r, requestBody, startedAt)
		next.ServeHTTP(response, r)
	})
}

func logRequestCompletion(response *responseLogger, r *http.Request, requestBody string, startedAt time.Time) {
	fields := []zap.Field{
		zap.String("method", r.Method),
		zap.String("path", r.URL.Path),
		zap.String("request_id", response.requestID),
		zap.Int("status", response.status),
		zap.Duration("duration", time.Since(startedAt)),
	}
	if response.status >= http.StatusInternalServerError {
		logging.Logger().Error("HTTP request completed", fields...)
	} else {
		logging.Logger().Info("HTTP request completed", fields...)
	}
	logging.Logger().Debug("HTTP request details",
		zap.String("request_id", response.requestID),
		zap.String("query", r.URL.RawQuery),
		zap.String("user_agent", r.UserAgent()),
	)
	if requestBody != "" {
		logging.Logger().Debug("HTTP request body",
			zap.String("request_id", response.requestID),
			zap.String("method", r.Method),
			zap.String("path", r.URL.Path),
			zap.String("body", requestBody),
		)
	}
}

const maxLoggedRequestBodySize = 1 << 20

// readRequestBodyForLog читает тело запроса для debug-лога и возвращает его обработчику.
func readRequestBodyForLog(r *http.Request) string {
	if !logging.Logger().Core().Enabled(zap.DebugLevel) || r.Body == nil || r.Body == http.NoBody {
		return ""
	}

	body, err := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(body))
	if err != nil {
		logging.Logger().Debug("HTTP request body read failed", zap.Error(err))
		return "[body read failed]"
	}
	if len(body) == 0 {
		return ""
	}
	if len(body) > maxLoggedRequestBodySize {
		return "[body omitted: exceeds 1 MiB]"
	}

	contentType := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]))
	if contentType == "multipart/form-data" {
		return "[multipart body omitted]"
	}
	if contentType == "application/json" || strings.HasSuffix(contentType, "+json") ||
		strings.HasPrefix(contentType, "text/") || contentType == "application/x-www-form-urlencoded" {
		return string(body)
	}
	return "[binary body omitted]"
}
