package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"time"

	"google.golang.org/grpc"
)

const maxGRPCMessageSize = 12 << 20

func serveGRPC(ctx context.Context, server *grpc.Server, metrics *http.Server, listener net.Listener, shutdownTimeout time.Duration, markNotServing func()) error {
	defer server.Stop()

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- server.Serve(listener)
	}()

	metricsErr := make(chan error, 1)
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
	slog.Info("stopping chat grpc server")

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
		slog.Info("chat grpc server stopped gracefully")

	case <-shutdownCtx.Done():
		grpcShutdownErr = shutdownCtx.Err()
		slog.Warn("chat shutdown timeout exceeded; stopping active RPCs")

		server.Stop()
		<-grpcDone
	}

	metricsShutdownErr := <-metricsDone

	if metricsShutdownErr != nil {
		_ = metrics.Close()
	}

	if !grpcFinished {
		grpcErr = <-serveErr
	}

	if !metricsFinished {
		metricsServeErr = <-metricsErr
	}

	if errors.Is(grpcErr, grpc.ErrServerStopped) {
		grpcErr = nil
	}

	if errors.Is(metricsServeErr, http.ErrServerClosed) {
		metricsServeErr = nil
	}

	return errors.Join(
		grpcErr,
		metricsServeErr,
		grpcShutdownErr,
		metricsShutdownErr,
	)
}
