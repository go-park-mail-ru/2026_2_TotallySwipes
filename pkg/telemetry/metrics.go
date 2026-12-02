package telemetry

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel/attribute"
	otelprom "go.opentelemetry.io/otel/exporters/prometheus"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

type Telemetry struct {
	Provider       *sdkmetric.MeterProvider
	Handler        http.Handler
	TracerProvider *sdktrace.TracerProvider
}

func New(ctx context.Context, serviceName string) (*Telemetry, error) {

	cfg := Load()
	serviceResource := resource.NewSchemaless(attribute.String("service.name", serviceName))

	traces, err := newTracerProvider(ctx, serviceResource, cfg)

	if err != nil {
		return nil, err
	}

	registry := prometheus.NewRegistry()

	exporter, err := otelprom.New(otelprom.WithRegisterer(registry))

	if err != nil {
		_ = traces.Shutdown(ctx)
		return nil, fmt.Errorf("create prometheus exporter: %w", err)
	}

	provider := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(exporter),
		sdkmetric.WithResource(serviceResource),
	)

	return &Telemetry{
		Provider:       provider,
		TracerProvider: traces,
		Handler: promhttp.HandlerFor(
			registry,
			promhttp.HandlerOpts{},
		),
	}, nil
}

func (t *Telemetry) Shutdown(ctx context.Context) error {

	return errors.Join(t.TracerProvider.Shutdown(ctx), t.Provider.Shutdown(ctx))
}
