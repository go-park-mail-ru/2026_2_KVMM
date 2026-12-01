package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/mux"
)

func TestHTTPMiddlewareAndHandler(t *testing.T) {
	router := mux.NewRouter()
	router.HandleFunc("/posts/{uid}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }).Methods(http.MethodGet)
	w := httptest.NewRecorder()
	HTTPMiddleware("posts", router).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/posts/42", nil))
	if w.Code != http.StatusTeapot {
		t.Fatalf("middleware response = %d", w.Code)
	}
	w = httptest.NewRecorder()
	Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "kvmm_http_requests_total") {
		t.Fatalf("metrics response = %d %s", w.Code, w.Body.String())
	}
}

func TestStatusWriterMethods(t *testing.T) {
	recorder := httptest.NewRecorder()
	writer := &statusWriter{ResponseWriter: recorder, status: http.StatusOK}
	writer.WriteHeader(http.StatusCreated)
	writer.WriteHeader(http.StatusInternalServerError)
	if writer.status != http.StatusCreated || recorder.Code != http.StatusCreated {
		t.Fatalf("WriteHeader() = %d/%d", writer.status, recorder.Code)
	}
	if _, err := writer.Write([]byte("body")); err != nil {
		t.Fatal(err)
	}
	if writer.Unwrap() != recorder {
		t.Fatal("Unwrap() did not return original writer")
	}
	freshRecorder := httptest.NewRecorder()
	fresh := &statusWriter{ResponseWriter: freshRecorder, status: http.StatusOK}
	fresh.Flush()
	if !fresh.wroteHeader || freshRecorder.Code != http.StatusOK {
		t.Fatalf("Flush() = %+v", fresh)
	}
	if _, _, err := fresh.Hijack(); err != http.ErrNotSupported {
		t.Fatalf("Hijack() = %v", err)
	}
}
