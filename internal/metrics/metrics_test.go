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
	router.Use(RouteMiddleware)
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

func TestHTTPMiddlewareUsesRouteTemplate(t *testing.T) {
	router := mux.NewRouter()
	router.Use(RouteMiddleware)
	router.HandleFunc("/api/profile/interests/{uid}", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }).Methods(http.MethodDelete)
	handler := HTTPMiddleware("route-test", router)
	for _, path := range []string{"/api/profile/interests/123", "/api/profile/interests/456?foo=bar", "/missing/secret"} {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodDelete, path, nil))
	}
	w := httptest.NewRecorder()
	Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !strings.Contains(w.Body.String(), `route="/api/profile/interests/{uid}",service="route-test",status="204"} 2`) {
		t.Fatal("requests were not aggregated under route template")
	}
	if strings.Contains(w.Body.String(), "/api/profile/interests/123") || strings.Contains(w.Body.String(), "/missing/secret") {
		t.Fatal("raw path leaked into metric labels")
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
