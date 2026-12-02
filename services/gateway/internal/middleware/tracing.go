package middleware

import (
	"net/http"

	"github.com/gorilla/mux"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
)

func Tracing(router *mux.Router, provider trace.TracerProvider) func(http.Handler) http.Handler {

	return func(next http.Handler) http.Handler {
		return otelhttp.NewHandler(next, "HTTP",
			otelhttp.WithTracerProvider(provider),
			otelhttp.WithMeterProvider(noop.NewMeterProvider()),
			otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string {

				var match mux.RouteMatch

				if router.Match(r, &match) && match.Route != nil {

					if route, err := match.Route.GetPathTemplate(); err == nil {
						return r.Method + " " + route
					}
				}

				return r.Method + " unmatched"
			}),
		)
	}
}
