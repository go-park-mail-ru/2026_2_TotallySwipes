package telemetry

import (
	"os"
	"strings"
)

type Config struct {
	TraceEndpoint string
}

func Load() Config {

	endpoint := strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"))

	if endpoint == "" {
		endpoint = strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
	}

	return Config{TraceEndpoint: endpoint}
}
