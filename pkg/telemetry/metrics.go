package telemetry

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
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
	registry       *prometheus.Registry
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
		registry:       registry,
		Handler: promhttp.HandlerFor(
			registry,
			promhttp.HandlerOpts{},
		),
	}, nil
}

// RegisterDB публикует состояние пула соединений go_sql_* с меткой db_name:
// открытые и занятые соединения, лимит пула, число и время ожиданий свободного соединения.
func (t *Telemetry) RegisterDB(db *sql.DB, name string) error {

	if err := t.registry.Register(collectors.NewDBStatsCollector(db, name)); err != nil {
		return fmt.Errorf("register db stats collector: %w", err)
	}

	return nil
}

func (t *Telemetry) Shutdown(ctx context.Context) error {

	return errors.Join(t.TracerProvider.Shutdown(ctx), t.Provider.Shutdown(ctx))
}
