package httpapi

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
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
	body        responseBodyCapture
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
	w.body.Write(data)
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
		logRequestStart(r, requestBody)

		defer logRequestCompletion(response, r, requestBody, startedAt)
		next.ServeHTTP(response, r)
	})
}

func logRequestCompletion(response *responseLogger, r *http.Request, requestBody string, startedAt time.Time) {
	logger := logging.LoggerWithContext(r.Context())
	fields := append(requestFields(r),
		zap.Int("status", response.status),
		zap.Time("started_at", startedAt),
		zap.Duration("duration", time.Since(startedAt)),
	)
	responseBody := formatBodyForLog(response.Header().Get("Content-Type"), response.body.Bytes(), response.body.Truncated())
	if response.status >= http.StatusInternalServerError {
		errorFields := append(fields,
			zap.String("request_body", requestBody),
			zap.String("response_body", responseBody),
		)
		logger.Error("HTTP request failed", errorFields...)
		return
	}
	logger.Info("HTTP request completed", fields...)
	if logging.DebugEnabled() {
		logger.Debug("HTTP response payload", append(fields, zap.String("body", responseBody))...)
	}
}

const maxLoggedBodySize = 64 << 10

// responseBodyCapture хранит ограниченное тело HTTP-ответа для debug-трассировки и 5xx-диагностики.
type responseBodyCapture struct {
	buffer    bytes.Buffer
	truncated bool
}

func (c *responseBodyCapture) Write(data []byte) {
	if c.truncated {
		return
	}
	remaining := maxLoggedBodySize - c.buffer.Len()
	if remaining <= 0 {
		c.truncated = true
		return
	}
	if len(data) > remaining {
		_, _ = c.buffer.Write(data[:remaining])
		c.truncated = true
		return
	}
	_, _ = c.buffer.Write(data)
}

func (c *responseBodyCapture) Bytes() []byte {
	return c.buffer.Bytes()
}

func (c *responseBodyCapture) Truncated() bool {
	return c.truncated
}

// readRequestBodyForLog читает безопасное ограниченное тело запроса и восстанавливает его для обработчика.
func readRequestBodyForLog(r *http.Request) string {
	if r.Body == nil || r.Body == http.NoBody {
		return ""
	}
	if r.ContentLength > maxLoggedBodySize || r.ContentLength < 0 {
		return "[body omitted: exceeds 64 KiB or has unknown size]"
	}
	contentType := normalizedContentType(r.Header.Get("Content-Type"))
	if !isLoggableBody(contentType) {
		return "[body omitted]"
	}
	body, err := io.ReadAll(r.Body)
	r.Body = io.NopCloser(bytes.NewReader(body))
	if err != nil {
		logging.LoggerWithContext(r.Context()).Debug("HTTP request body read failed", zap.Error(err))
		return "[body read failed]"
	}
	return formatBodyForLog(contentType, body, false)
}

// logRequestStart добавляет начало запроса и его безопасное тело в debug-трассу.
func logRequestStart(r *http.Request, requestBody string) {
	if !logging.DebugEnabled() {
		return
	}
	logger := logging.LoggerWithContext(r.Context())
	fields := requestFields(r)
	logger.Debug("HTTP request started", fields...)
	if requestBody != "" {
		logger.Debug("HTTP request payload", append(fields, zap.String("body", requestBody))...)
	}
}

func requestFields(r *http.Request) []zap.Field {
	remoteAddress, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remoteAddress = r.RemoteAddr
	}
	return []zap.Field{
		zap.String("method", r.Method),
		zap.String("path", r.URL.Path),
		zap.String("query", redactQuery(r.URL.RawQuery)),
		zap.String("remote_addr", remoteAddress),
		zap.String("user_agent", r.UserAgent()),
		zap.String("content_type", normalizedContentType(r.Header.Get("Content-Type"))),
		zap.Int64("content_length", r.ContentLength),
	}
}

func normalizedContentType(header string) string {
	return strings.ToLower(strings.TrimSpace(strings.Split(header, ";")[0]))
}

func isLoggableBody(contentType string) bool {
	return contentType == "application/json" || strings.HasSuffix(contentType, "+json") || contentType == "application/x-www-form-urlencoded"
}

func formatBodyForLog(contentType string, body []byte, truncated bool) string {
	if truncated || len(body) > maxLoggedBodySize {
		return "[body omitted: exceeds 64 KiB]"
	}
	if len(body) == 0 {
		return ""
	}
	if !isLoggableBody(contentType) {
		return "[body omitted]"
	}
	if contentType == "application/x-www-form-urlencoded" {
		values, err := url.ParseQuery(string(body))
		if err != nil {
			return "[form body omitted: invalid encoding]"
		}
		for key := range values {
			if isSensitiveField(key) {
				values[key] = []string{"[REDACTED]"}
			}
		}
		return values.Encode()
	}

	var payload any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil {
		return "[json body omitted: invalid JSON]"
	}
	redactJSONPayload(payload)
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "[json body omitted: encode failed]"
	}
	return string(encoded)
}

func redactJSONPayload(value any) {
	switch payload := value.(type) {
	case map[string]any:
		for key, item := range payload {
			if isSensitiveField(key) {
				payload[key] = "[REDACTED]"
				continue
			}
			redactJSONPayload(item)
		}
	case []any:
		for _, item := range payload {
			redactJSONPayload(item)
		}
	}
}

func redactQuery(rawQuery string) string {
	if rawQuery == "" {
		return ""
	}
	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return "[query omitted: invalid encoding]"
	}
	for key := range values {
		if isSensitiveField(key) {
			values[key] = []string{"[REDACTED]"}
		}
	}
	return values.Encode()
}

func isSensitiveField(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	switch name {
	case "password", "confirm_password", "token", "access_token", "refresh_token", "csrf_token", "session_id", "authorization", "cookie", "code", "verification_code":
		return true
	}
	return strings.Contains(name, "password") || strings.Contains(name, "secret") || strings.Contains(name, "token")
}
