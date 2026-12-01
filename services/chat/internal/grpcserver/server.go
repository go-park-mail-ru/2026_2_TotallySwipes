// Package grpcserver содержит интерсепторы входящих gRPC-вызовов сервиса.
package grpcserver

import (
	"context"
	"log/slog"
	"runtime/debug"
	"time"

	"dating-app/services/chat/internal/requestctx"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// RecoveryInterceptor превращает панику обработчика в codes.Internal.
func RecoveryInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
	defer func() {
		if r := recover(); r != nil {
			slog.ErrorContext(ctx, "grpc panic", "method", info.FullMethod, "panic", r, "stack", string(debug.Stack()))
			err = status.Error(codes.Internal, "internal error")
		}
	}()
	return handler(ctx, req)
}

// RequestIDInterceptor берёт request ID из входящих метаданных или генерирует новый.
func RequestIDInterceptor(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	id := ""
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if values := md.Get(requestctx.MetadataKey); len(values) > 0 {
			id = values[0]
		}
	}
	if id == "" {
		id = uuid.NewString()
	}
	return handler(context.WithValue(ctx, requestctx.RequestIDKey{}, id), req)
}

// LoggingInterceptor пишет метод, код ответа и длительность вызова.
func LoggingInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	start := time.Now()
	resp, err := handler(ctx, req)

	code := status.Code(err)
	level := slog.LevelInfo
	switch code {
	case codes.Internal, codes.Unknown, codes.DataLoss, codes.Unimplemented:
		level = slog.LevelError
	case codes.Unavailable, codes.DeadlineExceeded:
		level = slog.LevelWarn
	}
	slog.Log(ctx, level, "grpc request", "method", info.FullMethod, "code", code.String(), "duration", time.Since(start))
	return resp, err
}

type contextualStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *contextualStream) Context() context.Context {
	return s.ctx
}

func StreamRequestIDInterceptor(srv any, stream grpc.ServerStream, _ *grpc.StreamServerInfo, handler grpc.StreamHandler) error {

	id := ""

	if md, ok := metadata.FromIncomingContext(stream.Context()); ok {
		if values := md.Get(requestctx.MetadataKey); len(values) > 0 {
			id = values[0]
		}
	}

	if id == "" {
		id = uuid.NewString()
	}

	ctx := context.WithValue(stream.Context(), requestctx.RequestIDKey{}, id)

	return handler(srv, &contextualStream{ServerStream: stream, ctx: ctx})
}

func StreamRecoveryInterceptor(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) (err error) {
	defer func() {
		if r := recover(); r != nil {
			slog.ErrorContext(
				stream.Context(),
				"grpc stream panic",
				"method", info.FullMethod,
				"panic", r,
				"stack", string(debug.Stack()),
			)

			err = status.Error(codes.Internal, "internal error")
		}
	}()

	return handler(srv, stream)
}

func StreamLoggingInterceptor(srv any, stream grpc.ServerStream, info *grpc.StreamServerInfo, handler grpc.StreamHandler) error {

	start := time.Now()

	slog.InfoContext(
		stream.Context(),
		"grpc stream started",
		"method", info.FullMethod,
	)

	err := handler(srv, stream)

	code := status.Code(err)
	level := slog.LevelInfo

	switch code {
	case codes.Internal, codes.Unknown, codes.DataLoss, codes.Unimplemented:
		level = slog.LevelError
	case codes.Unavailable, codes.DeadlineExceeded:
		level = slog.LevelWarn
	}

	slog.Log(
		stream.Context(),
		level,
		"grpc stream finished",
		"method", info.FullMethod,
		"code", code.String(),
		"duration", time.Since(start),
	)

	return err
}
