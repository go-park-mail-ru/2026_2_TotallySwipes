package telemetry

import (
	"context"
	"fmt"
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel/attribute"
	otelprom "go.opentelemetry.io/otel/exporters/prometheus"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
)

type Telemetry struct {
	Provider *sdkmetric.MeterProvider
	Handler  http.Handler
}

func New(serviceName string) (*Telemetry, error) {

	registry := prometheus.NewRegistry()

	exporter, err := otelprom.New(otelprom.WithRegisterer(registry))

	if err != nil {
		return nil, fmt.Errorf("create prometheus exporter: %w", err)
	}

	serviceResource := resource.NewSchemaless(attribute.String("service.name", serviceName))

	provider := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(exporter),
		sdkmetric.WithResource(serviceResource),
	)

	return &Telemetry{
		Provider: provider,
		Handler: promhttp.HandlerFor(
			registry,
			promhttp.HandlerOpts{},
		),
	}, nil
}

func (t *Telemetry) Shutdown(ctx context.Context) error {

	return t.Provider.Shutdown(ctx)
}
