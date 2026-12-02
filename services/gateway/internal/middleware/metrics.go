package middleware

import (
	"fmt"
	"net/http"
	"time"

	"github.com/gorilla/mux"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

func NewMetrics(router *mux.Router, provider metric.MeterProvider) (func(http.Handler) http.Handler, error) {

	meter := provider.Meter("dating-app/services/gateway/http")

	requests, err := meter.Int64Counter(
		"http.server.requests",
		metric.WithDescription("Количество завершенных HTTP-запросов"),
	)

	if err != nil {
		return nil, fmt.Errorf("create HTTP request counter: %w", err)
	}

	duration, err := meter.Float64Histogram(
		"http.server.request.duration",
		metric.WithDescription("Длительность HTTP-запроса"),
		metric.WithUnit("s"),
	)

	if err != nil {
		return nil, fmt.Errorf("create HTTP duration histogram: %w", err)
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			route := "unmatched"
			var match mux.RouteMatch

			if router.Match(r, &match) && match.Route != nil {

				if template, err := match.Route.GetPathTemplate(); err == nil {
					route = template
				}
			}

			recorder := &statusRecorder{
				ResponseWriter: w,
				status:         http.StatusOK,
			}

			next.ServeHTTP(recorder, r)

			attrs := metric.WithAttributes(
				attribute.String("http.request.method", r.Method),
				attribute.String("http.route", route),
				attribute.Int("http.response.status_code", recorder.status),
			)

			requests.Add(r.Context(), 1, attrs)

			duration.Record(r.Context(), time.Since(start).Seconds(), attrs)
		})

	}, nil
}
