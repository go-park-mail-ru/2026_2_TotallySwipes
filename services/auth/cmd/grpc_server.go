package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"google.golang.org/grpc"
)

// serveGRPC запускает gRPC и метрики и завершает оба сервера при остановке приложения.
func serveGRPC(ctx context.Context, server *grpc.Server, metrics *http.Server, listener net.Listener, shutdownTimeout time.Duration, markNotServing func()) error {

	defer server.Stop()
	defer metrics.Close()

	serveErr := make(chan error, 1)
	metricsErr := make(chan error, 1)

	go func() {
		serveErr <- server.Serve(listener)
	}()

	go func() {
		metricsErr <- metrics.ListenAndServe()
	}()

	var grpcErr, metricsServeErr error
	var grpcFinished, metricsFinished bool

	select {

	case grpcErr = <-serveErr:
		grpcFinished = true

	case metricsServeErr = <-metricsErr:
		metricsFinished = true

	case <-ctx.Done():
	}

	markNotServing()
	slog.Info("stopping auth servers")

	// Сигнальный контекст уже может быть отменён; остановке нужен отдельный таймаут.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	grpcDone := make(chan struct{})

	go func() {
		server.GracefulStop()
		close(grpcDone)
	}()

	metricsDone := make(chan error, 1)

	go func() {
		metricsDone <- metrics.Shutdown(shutdownCtx)
	}()

	var grpcShutdownErr error

	select {

	case <-grpcDone:
		slog.Info("auth grpc server stopped gracefully")

	case <-shutdownCtx.Done():
		grpcShutdownErr = shutdownCtx.Err()
		slog.Warn("auth shutdown timeout exceeded; stopping active RPCs")

		server.Stop()
		<-grpcDone
	}

	metricsShutdownErr := <-metricsDone

	if metricsShutdownErr != nil {
		slog.Warn("auth metrics shutdown failed; closing active HTTP connections", "error", metricsShutdownErr)
		_ = metrics.Close()
	}

	if !grpcFinished {
		grpcErr = <-serveErr
	}

	if !metricsFinished {
		metricsServeErr = <-metricsErr
	}

	var result error

	if grpcErr != nil && !errors.Is(grpcErr, grpc.ErrServerStopped) {
		result = errors.Join(result, fmt.Errorf("serve auth grpc: %w", grpcErr))
	}

	if metricsServeErr != nil && !errors.Is(metricsServeErr, http.ErrServerClosed) {
		result = errors.Join(result, fmt.Errorf("serve auth metrics: %w", metricsServeErr))
	}

	if grpcShutdownErr != nil {
		result = errors.Join(result, fmt.Errorf("shutdown auth grpc: %w", grpcShutdownErr))
	}

	if metricsShutdownErr != nil {
		result = errors.Join(result, fmt.Errorf("shutdown auth metrics: %w", metricsShutdownErr))
	}

	return result
}
