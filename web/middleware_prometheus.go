package web

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// http metrics tracked per-route
var (
	httpRequestsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Namespace: "http",
		Name:      "requests_total",
		Help:      "Total number of HTTP requests.",
	}, []string{"method", "path", "status"})

	httpRequestDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "http",
		Name:      "request_duration_seconds",
		Help:      "Duration of HTTP requests in seconds.",
	}, []string{"method", "path"})
)

// prometheusMiddleware records per-route HTTP request counts and durations.
func prometheusMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ww := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(ww, r)
		duration := time.Since(start)

		// the router sets r.Pattern to e.g. "GET /a.php", or leaves it empty if nothing matched
		_, routePattern, _ := strings.Cut(r.Pattern, " ")
		if routePattern == "/" {
			routePattern = "/*" // keeps the label that existing dashboards know
		}
		// the method is client input, so unknown ones share one label to keep the number of series bounded
		method := r.Method
		switch method {
		case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
			http.MethodDelete, http.MethodConnect, http.MethodOptions, http.MethodTrace:
		default:
			method = "other"
		}
		httpRequestsTotal.WithLabelValues(method, routePattern, fmt.Sprintf("%d", ww.status)).Inc()
		httpRequestDuration.WithLabelValues(method, routePattern).Observe(duration.Seconds())
	})
}
