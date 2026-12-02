package middleware_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dating-app/services/gateway/internal/middleware"
	"github.com/gorilla/mux"
	"github.com/gorilla/websocket"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func traceProvider(t *testing.T) (*sdktrace.TracerProvider, *tracetest.InMemoryExporter) {

	t.Helper()
	exporter := tracetest.NewInMemoryExporter()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })
	return provider, exporter
}

func TestHTTPTracingPreservesParentAndRouteTemplate(t *testing.T) {

	old := otel.GetTextMapPropagator()
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() { otel.SetTextMapPropagator(old) })
	provider, exporter := traceProvider(t)
	router := mux.NewRouter()
	router.HandleFunc("/chats/{id}", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	req := httptest.NewRequest(http.MethodGet, "/chats/42", nil)
	req.Header.Set("traceparent", "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01")
	recorder := httptest.NewRecorder()
	middleware.Tracing(router, provider)(router).ServeHTTP(recorder, req)
	spans := exporter.GetSpans()

	if recorder.Code != http.StatusNoContent || len(spans) != 1 {
		t.Fatalf("status=%d spans=%d", recorder.Code, len(spans))
	}
	if spans[0].Name != "GET /chats/{id}" || spans[0].SpanContext.TraceID().String() != "0123456789abcdef0123456789abcdef" || spans[0].Parent.SpanID().String() != "0123456789abcdef" {
		t.Fatalf("unexpected span: %+v", spans[0])
	}
}

func TestHTTPTracingSupportsWebSocketUpgrade(t *testing.T) {

	provider, _ := traceProvider(t)
	router := mux.NewRouter()
	router.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		_ = conn.Close()
	})
	server := httptest.NewServer(middleware.Tracing(router, provider)(router))
	defer server.Close()

	conn, response, err := websocket.DefaultDialer.Dial(strings.Replace(server.URL, "http", "ws", 1)+"/ws", nil)

	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	if response.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("status=%d", response.StatusCode)
	}
}
