package grpc

import (
	"context"
	"errors"
	"log/slog"
	"strconv"

	"dating-app/pkg/onlineconf"
	"dating-app/services/matching/internal/model"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func matchError(ctx context.Context, err error) error {

	if err == nil {
		return nil
	}

	if errors.Is(err, context.Canceled) {
		return status.Error(codes.Canceled, "request canceled")
	}

	if errors.Is(err, context.DeadlineExceeded) {
		return status.Error(codes.DeadlineExceeded, "request deadline exceeded")
	}

	for _, mapping := range []struct {
		err    error
		code   codes.Code
		reason string
	}{
		{model.ErrInvalidMatchesRequest, codes.InvalidArgument, "VALIDATION_ERROR"},
		{model.ErrInvalidFeedRequest, codes.InvalidArgument, "VALIDATION_ERROR"},
		{model.ErrInvalidSwipe, codes.InvalidArgument, "VALIDATION_ERROR"},
		{model.ErrInsufficientSuperlikes, codes.FailedPrecondition, "INSUFFICIENT_SUPERLIKES"},
		{model.ErrMatchAlreadyExists, codes.AlreadyExists, "MATCH_ALREADY_EXISTS"},
		{model.ErrChatUnavailable, codes.Unavailable, "SUPERLIKES_UNAVAILABLE"},
		{model.ErrInvalidAmountSuperlikes, codes.InvalidArgument, "VALIDATION_ERROR"},
		{model.ErrInvalidPaymentRequest, codes.InvalidArgument, "VALIDATION_ERROR"},
		{model.ErrInvalidPaymentNotification, codes.InvalidArgument, "INVALID_PAYMENT_NOTIFICATION"},
		{model.ErrPaymentNotFound, codes.NotFound, "PAYMENT_NOT_FOUND"},
		{model.ErrIdempotencyConflict, codes.AlreadyExists, "IDEMPOTENCY_CONFLICT"},
		{model.ErrPaymentProviderUnavailable, codes.Unavailable, "PAYMENT_PROVIDER_UNAVAILABLE"},
		{model.ErrInvalidEventResults, codes.InvalidArgument, "VALIDATION_ERROR"},
		{model.ErrProfileRequired, codes.FailedPrecondition, "PROFILE_REQUIRED"},
		{model.ErrProfileIncomplete, codes.PermissionDenied, "PROFILE_REQUIRED"},
		{model.ErrLocationRequired, codes.FailedPrecondition, "LOCATION_REQUIRED"},
		{model.ErrMatchNotFound, codes.NotFound, "MATCH_NOT_FOUND"},
		{model.ErrProfileNotFound, codes.NotFound, "PROFILE_NOT_FOUND"},
		{model.ErrNotFound, codes.NotFound, "NOT_FOUND"},
		{model.ErrNoEvents, codes.FailedPrecondition, "NO_EVENTS"},
		{model.ErrResultAlreadySubmitted, codes.AlreadyExists, "RESULT_ALREADY_SUBMITTED"},
		{model.ErrSearchStateConflict, codes.FailedPrecondition, "SEARCH_STATE_CONFLICT"},
		{model.ErrTimepadTimeout, codes.DeadlineExceeded, "TIMEPAD_TIMEOUT"},
		{model.ErrFeatureDisabled, codes.FailedPrecondition, "FEATURE_DISABLED"},
	} {
		if errors.Is(err, mapping.err) {
			info := &errdetails.ErrorInfo{Reason: mapping.reason, Domain: "matching"}
			var insufficient *model.InsufficientSuperlikesError

			if errors.As(err, &insufficient) {
				info.Metadata = map[string]string{
					"balance":         strconv.FormatInt(insufficient.Balance.Balance, 10),
					"balance_version": strconv.FormatInt(insufficient.Balance.Version, 10),
				}
			}

			result, detailsErr := status.New(mapping.code, mapping.err.Error()).WithDetails(info)

			if detailsErr == nil {
				return result.Err()
			}
		}
	}

	if onlineconf.IsUnavailable(err) {
		return status.Convert(err).Err()
	}

	// Ошибки недоступного Profile сохраняют транспортный код без внутренних подробностей.

	if status.Code(err) == codes.Unavailable {
		return status.Error(codes.Unavailable, "profile service unavailable")
	}

	slog.ErrorContext(ctx, "matching grpc request failed", "error", err)
	return status.Error(codes.Internal, "internal matching error")
}
