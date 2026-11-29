package grpcserver_test

import (
	"context"
	"testing"

	"dating-app/services/matching/internal/grpcserver"
	"dating-app/services/matching/internal/requestctx"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestRequestIDAvailableToServiceLogger(t *testing.T) {

	for _, id := range []string{"gateway-request-42", ""} {
		ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(requestctx.MetadataKey, id))

		_, err := grpcserver.RequestIDInterceptor(ctx, nil, nil, func(ctx context.Context, _ any) (any, error) {
			actual := requestctx.RequestIDFromContext(ctx)

			if id != "" {
				if actual != id {
					t.Fatalf("request ID = %q, want %q", actual, id)
				}
			} else if _, err := uuid.Parse(actual); err != nil {
				t.Fatalf("missing generated request ID: %q", actual)
			}

			return nil, nil
		})

		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestRecoveryHidesPanicDetails(t *testing.T) {

	_, err := grpcserver.RecoveryInterceptor(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/test/Call"}, func(context.Context, any) (any, error) {
		panic("internal implementation details")
	})

	if status.Code(err) != codes.Internal || status.Convert(err).Message() != "internal error" {
		t.Fatalf("unexpected public error: %v", err)
	}
}
