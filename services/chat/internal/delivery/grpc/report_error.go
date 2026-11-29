package grpc

import (
	"context"
	"dating-app/services/chat/internal/model"
	"errors"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"log/slog"
)

func reportError(ctx context.Context, err error) error {

	switch {

	case err == nil:
		return nil

	case errors.Is(err, model.ErrInvalidUserID), errors.Is(err, model.ErrInvalidReportTarget), errors.Is(err, model.ErrInvalidReportText), errors.Is(err, model.ErrInvalidReportsQuery), errors.Is(err, model.ErrInvalidReportReview), errors.Is(err, model.ErrInvalidReportReason):
		return status.Error(codes.InvalidArgument, "invalid report request")

	case errors.Is(err, model.ErrReportAdminRequired):
		return status.Error(codes.PermissionDenied, "admin access denied")

	case errors.Is(err, model.ErrReportNotFound):
		return status.Error(codes.NotFound, "report not found")

	case errors.Is(err, model.ErrReportAlreadyReviewed):
		return status.Error(codes.AlreadyExists, "report already reviewed")

	case errors.Is(err, model.ErrReportAuthUnavailable):
		return status.Error(codes.Unavailable, "account blocking unavailable")

	case errors.Is(err, model.ErrReportTargetNotFound):
		return status.Error(codes.NotFound, "user not found")

	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "request canceled")

	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "request deadline exceeded")

	default:
		slog.ErrorContext(ctx, "report grpc request failed", "error", err)

		return status.Error(codes.Internal, "internal report error")
	}
}
