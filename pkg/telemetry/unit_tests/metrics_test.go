package telemetry_test

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"dating-app/pkg/telemetry"
)

func TestMetricsWithoutTraceEndpoint(t *testing.T) {

	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "")
	ctx := context.Background()
	provider, err := telemetry.New(ctx, "test")

	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := provider.Shutdown(ctx); err != nil {
			t.Errorf("shutdown telemetry: %v", err)
		}
	}()

	_, span := provider.TracerProvider.Tracer("test").Start(ctx, "disabled")
	defer span.End()

	if span.IsRecording() {
		t.Fatal("tracing must be disabled without endpoint")
	}

	counter, err := provider.Provider.Meter("test").Int64Counter("test.requests")

	if err != nil {
		t.Fatal(err)
	}

	counter.Add(ctx, 1)
	recorder := httptest.NewRecorder()
	provider.Handler.ServeHTTP(recorder, httptest.NewRequest("GET", "/metrics", nil))

	if recorder.Code != 200 || !strings.Contains(recorder.Body.String(), "test_requests_total") {
		t.Fatalf("metrics missing: %s", recorder.Body.String())
	}
}
