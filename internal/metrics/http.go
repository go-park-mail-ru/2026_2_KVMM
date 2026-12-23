// Package metrics предоставляет Prometheus-метрики HTTP-сервисов приложения.
package metrics

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gorilla/mux"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	registerOnce  sync.Once
	requestsTotal *prometheus.CounterVec
	errorsTotal   *prometheus.CounterVec
	duration      *prometheus.HistogramVec
)

type routeKey struct{}

// RouteMiddleware сохраняет шаблон маршрута внутри gorilla/mux.
func RouteMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if route, ok := r.Context().Value(routeKey{}).(*string); ok {
			if current := mux.CurrentRoute(r); current != nil {
				if template, err := current.GetPathTemplate(); err == nil && template != "" {
					*route = template
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// Handler возвращает обработчик endpoint /metrics в формате Prometheus.
func Handler() http.Handler {
	register()
	return promhttp.Handler()
}

// HTTPMiddleware собирает число запросов, ошибок и время ответа по сервису, методу и маршруту.
func HTTPMiddleware(service string, next http.Handler) http.Handler {
	register()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		startedAt := time.Now()
		response := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		route := "unmatched"
		r = r.WithContext(context.WithValue(r.Context(), routeKey{}, &route))

		next.ServeHTTP(response, r)

		labels := prometheus.Labels{
			"service": service,
			"method":  r.Method,
			"route":   route,
			"status":  strconv.Itoa(response.status),
		}
		requestsTotal.With(labels).Inc()
		duration.With(labels).Observe(time.Since(startedAt).Seconds())
		if response.status >= http.StatusBadRequest {
			errorsTotal.With(labels).Inc()
		}
	})
}

type statusWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

// WriteHeader сохраняет статус HTTP-ответа для метрики.
func (w *statusWriter) WriteHeader(status int) {
	if w.wroteHeader {
		return
	}
	w.status = status
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(status)
}

// Write отправляет тело ответа и устанавливает статус 200 при его отсутствии.
func (w *statusWriter) Write(data []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(data)
}

// Flush сохраняет совместимость с потоковыми HTTP-ответами.
func (w *statusWriter) Flush() {
	flusher, ok := w.ResponseWriter.(http.Flusher)
	if !ok {
		return
	}
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	flusher.Flush()
}

// Hijack сохраняет совместимость с WebSocket-подключениями.
func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hijacker, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	w.status = http.StatusSwitchingProtocols
	w.wroteHeader = true
	return hijacker.Hijack()
}

// Unwrap возвращает исходный ResponseWriter.
func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func register() {
	registerOnce.Do(func() {
		requestsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "kvmm",
			Subsystem: "http",
			Name:      "requests_total",
			Help:      "Total number of handled HTTP requests.",
		}, []string{"service", "method", "route", "status"})
		errorsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "kvmm",
			Subsystem: "http",
			Name:      "errors_total",
			Help:      "Total number of HTTP responses with status 400 or greater.",
		}, []string{"service", "method", "route", "status"})
		duration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: "kvmm",
			Subsystem: "http",
			Name:      "request_duration_seconds",
			Help:      "HTTP request duration in seconds.",
			Buckets:   prometheus.DefBuckets,
		}, []string{"service", "method", "route", "status"})

		prometheus.MustRegister(requestsTotal, errorsTotal, duration)
	})
}
