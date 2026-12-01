package client

import (
	"context"
	"errors"
	"log/slog"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func mapClientError(ctx context.Context, err error, mapping map[codes.Code]error, unexpected error) error {

	if err == nil {
		return nil
	}

	code := status.Code(err)

	switch {
	case errors.Is(err, context.Canceled) || code == codes.Canceled:
		return context.Canceled

	case errors.Is(err, context.DeadlineExceeded) || code == codes.DeadlineExceeded:
		return context.DeadlineExceeded
	}

	if mapped, ok := mapping[code]; ok {
		return mapped
	}

	slog.ErrorContext(ctx, "unexpected dependency RPC error", "error", err, "mapped_error", unexpected)

	return unexpected
}
