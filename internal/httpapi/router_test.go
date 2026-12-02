package httpapi

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kvmm/internal/logging"

	"go.uber.org/zap"
)

func TestRequestLoggerRecoversPanic(t *testing.T) {
	handler := requestIDMiddleware(accessLogger(recoveryMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("test panic")
	}))))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("panic status = %d", w.Code)
	}
}

func TestRequestLoggerAddsRequestID(t *testing.T) {
	handler := requestIDMiddleware(accessLogger(recoveryMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if loggingID := r.Context().Value(struct{}{}); loggingID != nil {
			t.Fatal("request ID leaked under an unrelated context key")
		}
		w.WriteHeader(http.StatusNoContent)
	}))))
	w := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/request-id", nil)
	request.Header.Set("X-Request-ID", "client-request-123")
	handler.ServeHTTP(w, request)
	if got := w.Header().Get("X-Request-ID"); got == "" || got == "client-request-123" {
		t.Fatalf("request ID header = %q", got)
	}
}

func TestRouterHealthAndCORS(t *testing.T) {
	router := NewRouter(Dependencies{})
	w := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/health", nil)
	request.Header.Set("Origin", "http://localhost:8001")
	router.ServeHTTP(w, request)
	if w.Code != http.StatusOK || w.Header().Get("Access-Control-Allow-Origin") != "http://localhost:8001" {
		t.Fatalf("health response = %d, headers = %v", w.Code, w.Header())
	}
	w = httptest.NewRecorder()
	options := httptest.NewRequest(http.MethodOptions, "/api/feed", nil)
	router.ServeHTTP(w, options)
	if w.Code != http.StatusNoContent {
		t.Fatalf("options status = %d", w.Code)
	}
}

func TestResponseLoggerMethods(t *testing.T) {
	recorder := httptest.NewRecorder()
	response := &responseLogger{ResponseWriter: recorder, requestID: "request-1", status: http.StatusOK}
	response.WriteHeader(http.StatusCreated)
	response.WriteHeader(http.StatusInternalServerError)
	if response.status != http.StatusCreated || recorder.Code != http.StatusCreated {
		t.Fatalf("WriteHeader() status = %d, recorder = %d", response.status, recorder.Code)
	}
	if _, err := response.Write([]byte("body")); err != nil {
		t.Fatal(err)
	}
	if response.RequestID() != "request-1" || response.Unwrap() != recorder {
		t.Fatal("response logger accessors returned unexpected values")
	}

	freshRecorder := httptest.NewRecorder()
	fresh := &responseLogger{ResponseWriter: freshRecorder, status: http.StatusOK}
	fresh.Flush()
	if freshRecorder.Code != http.StatusOK || !fresh.wroteHeader {
		t.Fatalf("Flush() did not commit response: %+v", fresh)
	}
	if _, _, err := fresh.Hijack(); err != http.ErrNotSupported {
		t.Fatalf("Hijack() error = %v", err)
	}
}

func TestReadRequestBodyForLog(t *testing.T) {
	previous := logging.Logger()
	logging.SetDefault(zap.NewNop())
	t.Cleanup(func() { logging.SetDefault(previous) })
	if got := readRequestBodyForLog(httptest.NewRequest(http.MethodPost, "/", strings.NewReader("value"))); got != "[body omitted]" {
		t.Fatalf("non-debug logger body = %q", got)
	}

	logger, _, err := logging.New("debug")
	if err != nil {
		t.Fatal(err)
	}
	logging.SetDefault(logger)
	t.Cleanup(func() { _ = logger.Sync() })

	tests := []struct {
		name        string
		contentType string
		body        []byte
		want        string
	}{
		{name: "json", contentType: "application/json; charset=utf-8", body: []byte(`{"name":"Go"}`), want: `{"name":"Go"}`},
		{name: "text", contentType: "text/plain", body: []byte("hello"), want: "[body omitted]"},
		{name: "form", contentType: "application/x-www-form-urlencoded", body: []byte("key=value"), want: "key=value"},
		{name: "multipart", contentType: "multipart/form-data; boundary=part", body: []byte("--part"), want: "[body omitted]"},
		{name: "binary", contentType: "image/png", body: []byte{1, 2, 3}, want: "[body omitted]"},
		{name: "large", contentType: "application/json", body: bytes.Repeat([]byte("x"), maxLoggedBodySize+1), want: "[body omitted: exceeds 64 KiB or has unknown size]"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(test.body))
			request.Header.Set("Content-Type", test.contentType)
			if got := readRequestBodyForLog(request); got != test.want {
				t.Fatalf("readRequestBodyForLog() = %q, want %q", got, test.want)
			}
			body, err := io.ReadAll(request.Body)
			if err != nil || !bytes.Equal(body, test.body) {
				t.Fatalf("request body was not restored: %q, %v", body, err)
			}
		})
	}
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"password":"secret","nested":{"csrf_token":"csrf"}}`))
	request.Header.Set("Content-Type", "application/json")
	if got := readRequestBodyForLog(request); strings.Contains(got, "secret") || strings.Contains(got, "csrf\"") || !strings.Contains(got, "[REDACTED]") {
		t.Fatalf("readRequestBodyForLog() leaked secret: %q", got)
	}
}

func TestCORSVariants(t *testing.T) {
	nextCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		nextCalled = true
		w.WriteHeader(http.StatusAccepted)
	})
	for _, test := range []struct {
		name      string
		allowed   string
		origin    string
		method    string
		wantCode  int
		wantAllow bool
	}{
		{name: "matching origin", allowed: "https://nexly.test", origin: "https://nexly.test", method: http.MethodGet, wantCode: http.StatusAccepted, wantAllow: true},
		{name: "wildcard", allowed: "*", origin: "https://another.test", method: http.MethodGet, wantCode: http.StatusAccepted, wantAllow: true},
		{name: "foreign origin", allowed: "https://nexly.test", origin: "https://another.test", method: http.MethodGet, wantCode: http.StatusAccepted},
		{name: "preflight", allowed: "https://nexly.test", origin: "https://nexly.test", method: http.MethodOptions, wantCode: http.StatusNoContent, wantAllow: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			nextCalled = false
			request := httptest.NewRequest(test.method, "/", nil)
			request.Header.Set("Origin", test.origin)
			w := httptest.NewRecorder()
			cors(next, test.allowed).ServeHTTP(w, request)
			if w.Code != test.wantCode || (w.Header().Get("Access-Control-Allow-Origin") != "") != test.wantAllow {
				t.Fatalf("CORS response = %d headers=%v", w.Code, w.Header())
			}
			if test.method == http.MethodOptions && nextCalled {
				t.Fatal("preflight must not call downstream handler")
			}
		})
	}
}
