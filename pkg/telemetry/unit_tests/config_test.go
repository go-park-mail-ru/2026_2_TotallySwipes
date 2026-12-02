package telemetry_test

import (
	"testing"

	"dating-app/pkg/telemetry"
)

func TestLoadTraceEndpoint(t *testing.T) {

	for _, tc := range []struct {
		name, common, traces, want string
	}{
		{name: "disabled"},
		{name: "common endpoint", common: "http://tempo:4317", want: "http://tempo:4317"},
		{name: "trace endpoint priority", common: "http://common:4317", traces: "http://traces:4317", want: "http://traces:4317"},
		{name: "empty trace endpoint", common: " http://tempo:4317 ", traces: "  ", want: "http://tempo:4317"},
	} {
		t.Run(tc.name, func(t *testing.T) {

			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", tc.common)
			t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", tc.traces)

			if cfg := telemetry.Load(); cfg.TraceEndpoint != tc.want {
				t.Fatalf("endpoint=%q want=%q", cfg.TraceEndpoint, tc.want)
			}
		})
	}
}
