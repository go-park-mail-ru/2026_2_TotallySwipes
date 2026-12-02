package telemetry

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

func newTracerProvider(ctx context.Context, serviceResource *resource.Resource, cfg Config) (*sdktrace.TracerProvider, error) {

	options := []sdktrace.TracerProviderOption{sdktrace.WithResource(serviceResource)}
	if cfg.TraceEndpoint == "" {
		options = append(options, sdktrace.WithSampler(sdktrace.NeverSample()))
		return sdktrace.NewTracerProvider(options...), nil
	}

	exporter, err := otlptracegrpc.New(ctx, otlptracegrpc.WithEndpointURL(cfg.TraceEndpoint))

	if err != nil {
		return nil, fmt.Errorf("create OTLP trace exporter: %w", err)
	}

	options = append(options, sdktrace.WithBatcher(exporter))

	return sdktrace.NewTracerProvider(options...), nil
}
