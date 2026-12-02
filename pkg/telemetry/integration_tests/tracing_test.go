package telemetry_test

import (
	"bytes"
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"dating-app/pkg/telemetry"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel/propagation"
	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/test/bufconn"
)

type collectedSpan struct {
	service string
	span    *tracepb.Span
}

type traceReceiver struct {
	collector.UnimplementedTraceServiceServer
	mu    sync.Mutex
	spans []collectedSpan
}

func (r *traceReceiver) Export(_ context.Context, req *collector.ExportTraceServiceRequest) (*collector.ExportTraceServiceResponse, error) {

	r.mu.Lock()
	defer r.mu.Unlock()

	for _, resource := range req.ResourceSpans {

		name := ""

		for _, attr := range resource.Resource.Attributes {
			if attr.Key == "service.name" {
				name = attr.Value.GetStringValue()
			}
		}

		for _, scope := range resource.ScopeSpans {
			for _, span := range scope.Spans {
				r.spans = append(r.spans, collectedSpan{service: name, span: span})
			}
		}
	}

	return &collector.ExportTraceServiceResponse{}, nil
}

type forwardingHealth struct {
	healthpb.UnimplementedHealthServer
	next healthpb.HealthClient
}

func (s *forwardingHealth) Check(ctx context.Context, req *healthpb.HealthCheckRequest) (*healthpb.HealthCheckResponse, error) {

	if s.next != nil {
		return s.next.Check(ctx, req)
	}

	return &healthpb.HealthCheckResponse{Status: healthpb.HealthCheckResponse_SERVING}, nil
}

func connectHealth(t *testing.T, client, server *telemetry.Telemetry, next healthpb.HealthClient) healthpb.HealthClient {

	t.Helper()
	listener := bufconn.Listen(1 << 20)
	propagator := propagation.TraceContext{}
	srv := grpc.NewServer(grpc.StatsHandler(otelgrpc.NewServerHandler(
		otelgrpc.WithTracerProvider(server.TracerProvider),
		otelgrpc.WithPropagators(propagator),
	)))
	healthpb.RegisterHealthServer(srv, &forwardingHealth{next: next})
	go func() { _ = srv.Serve(listener) }()
	t.Cleanup(srv.Stop)

	conn, err := grpc.NewClient("passthrough:///trace-test",
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }),
		grpc.WithStatsHandler(otelgrpc.NewClientHandler(
			otelgrpc.WithTracerProvider(client.TracerProvider),
			otelgrpc.WithPropagators(propagator),
		)),
	)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = conn.Close() })
	return healthpb.NewHealthClient(conn)
}

func TestTraceAcrossServicesAndOTLPExport(t *testing.T) {

	listener, err := net.Listen("tcp", "127.0.0.1:0")

	if err != nil {
		t.Fatal(err)
	}

	receiver := &traceReceiver{}
	collectorServer := grpc.NewServer()
	collector.RegisterTraceServiceServer(collectorServer, receiver)
	go func() { _ = collectorServer.Serve(listener) }()
	t.Cleanup(collectorServer.Stop)

	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://"+listener.Addr().String())
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "")
	t.Setenv("OTEL_TRACES_SAMPLER", "always_on")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	providers := make([]*telemetry.Telemetry, 0, 3)

	for _, name := range []string{"gateway", "chat", "profile"} {

		provider, err := telemetry.New(ctx, name)

		if err != nil {
			t.Fatal(err)
		}

		providers = append(providers, provider)
		t.Cleanup(func() {
			shutdownCtx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			if err := provider.Shutdown(shutdownCtx); err != nil {
				t.Error(err)
			}
		})
	}

	profileClient := connectHealth(t, providers[1], providers[2], nil)
	chatClient := connectHealth(t, providers[0], providers[1], profileClient)
	callCtx, root := providers[0].TracerProvider.Tracer("test").Start(ctx, "GET /test")

	if _, err := chatClient.Check(callCtx, &healthpb.HealthCheckRequest{}); err != nil {
		t.Fatal(err)
	}

	traceID := root.SpanContext().TraceID()
	root.End()

	for {

		for _, provider := range providers {
			if err := provider.TracerProvider.ForceFlush(ctx); err != nil {
				t.Fatal(err)
			}
		}

		receiver.mu.Lock()
		spans := append([]collectedSpan{}, receiver.spans...)
		receiver.mu.Unlock()

		if len(spans) >= 5 {

			counts := map[string]int{}
			ids := map[string]bool{}

			for _, record := range spans {
				if !bytes.Equal(record.span.TraceId, traceID[:]) {
					t.Fatal("trace ID changed between services")
				}
				counts[record.service]++
				ids[string(record.span.SpanId)] = true
			}

			if counts["gateway"] != 2 || counts["chat"] != 2 || counts["profile"] != 1 {
				t.Fatalf("unexpected spans: %v", counts)
			}

			for _, record := range spans {
				if record.span.Name != "GET /test" && !ids[string(record.span.ParentSpanId)] {
					t.Fatal("span is disconnected from trace")
				}
			}

			return
		}

		select {
		case <-ctx.Done():
			t.Fatalf("missing exported spans: %d", len(spans))
		case <-time.After(10 * time.Millisecond):
		}
	}
}
