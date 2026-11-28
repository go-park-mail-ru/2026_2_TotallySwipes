package grpc

import (
	"context"
	"errors"
	"log/slog"

	"dating-app/services/onlineconf/internal/model"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Domain - домен ErrorInfo, по reason gateway выбирает HTTP-ответ
const Domain = "onlineconf"

var errorTable = []struct {
	err     error
	code    codes.Code
	reason  string
	message string
}{
	{model.ErrNotAdmin, codes.PermissionDenied, "FORBIDDEN", "Нет доступа к админке"},
	{model.ErrUserNotFound, codes.NotFound, "USER_NOT_FOUND", "Пользователь не найден"},
	{model.ErrNotFound, codes.NotFound, "NOT_FOUND", "Не найдено"},
	{model.ErrAlreadyExists, codes.AlreadyExists, "ALREADY_EXISTS", "Уже существует"},
	{model.ErrVersionConflict, codes.Aborted, "VERSION_CONFLICT", "Настройку уже изменили, обновите страницу"},
	{model.ErrNotAFlag, codes.FailedPrecondition, "NOT_A_FLAG", "Доступно только для флагов"},
	{model.ErrTooManyOverride, codes.FailedPrecondition, "TOO_MANY_OVERRIDES", "Слишком много исключений (максимум 10000). Используйте процент раскатки"},
	{model.ErrLastAdmin, codes.FailedPrecondition, "LAST_ADMIN", "Нельзя удалить последнего администратора"},
	{model.ErrNotRevertible, codes.FailedPrecondition, "NOT_REVERTIBLE", "Эту запись истории нельзя вернуть"},
}

func toStatus(ctx context.Context, err error) error {

	if err == nil {
		return nil
	}

	if errors.Is(err, context.Canceled) {
		return status.Error(codes.Canceled, "request canceled")
	}

	if errors.Is(err, context.DeadlineExceeded) {
		return status.Error(codes.DeadlineExceeded, "request deadline exceeded")
	}

	var verr *model.ValidationError

	if errors.As(err, &verr) {
		return withInfo(codes.InvalidArgument, "VALIDATION_ERROR", verr.Message, map[string]string{"field": verr.Field})
	}

	for _, e := range errorTable {
		if errors.Is(err, e.err) {
			return withInfo(e.code, e.reason, e.message, nil)
		}
	}

	slog.ErrorContext(ctx, "onlineconf grpc request failed", "error", err)
	return status.Error(codes.Internal, "internal onlineconf error")
}

func withInfo(code codes.Code, reason, message string, meta map[string]string) error {

	st, err := status.New(code, message).WithDetails(&errdetails.ErrorInfo{Reason: reason, Domain: Domain, Metadata: meta})

	if err != nil {
		return status.Error(code, message)
	}

	return st.Err()
}
