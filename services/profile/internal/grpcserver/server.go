// Package grpcserver содержит интерсепторы входящих gRPC-вызовов сервиса.
package grpcserver

import (
	"context"
	"log/slog"
	"runtime/debug"
	"time"

	"dating-app/services/profile/internal/grpcerr"
	"dating-app/services/profile/internal/model"
	"dating-app/services/profile/internal/requestctx"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// MaxMsgSize вмещает фото и остальные поля запроса.
const MaxMsgSize = model.PhotoMaxSize + 1<<20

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

// ErrorInterceptor переводит ошибки сервиса в статусы; непредусмотренные ошибки логируются целиком,
// клиенту уходит только codes.Internal.
func ErrorInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
	resp, err := handler(ctx, req)
	if err == nil {
		return resp, nil
	}

	converted := grpcerr.ToStatus(err)
	if !grpcerr.IsKnown(err) && status.Code(converted) == codes.Internal {
		slog.ErrorContext(ctx, "grpc handler failed", "method", info.FullMethod, "error", err)
	}
	return nil, converted
}
