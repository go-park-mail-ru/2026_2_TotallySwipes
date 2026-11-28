package handler

import (
	"context"
	"log/slog"
	"net/http"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	onlineConfDomain = "onlineconf"

	codeForbidden             = "FORBIDDEN"
	codeOnlineConfUnavailable = "ONLINECONF_UNAVAILABLE"
	codeRequestCanceled       = "REQUEST_CANCELED"

	msgForbidden             = "Нет доступа к админке"
	msgOnlineConfUnavailable = "Сервис настроек временно недоступен"
	msgRequestCanceled       = "Запрос отменён"

	statusClientClosedRequest = 499
)

// onlineConfStatus переводит reason ошибки onlineconf в HTTP-статус
var onlineConfStatus = map[string]int{
	codeForbidden:        http.StatusForbidden,
	"USER_NOT_FOUND":     http.StatusNotFound,
	"NOT_FOUND":          http.StatusNotFound,
	"ALREADY_EXISTS":     http.StatusConflict,
	"VERSION_CONFLICT":   http.StatusConflict,
	"NOT_A_FLAG":         http.StatusBadRequest,
	"TOO_MANY_OVERRIDES": http.StatusBadRequest,
	"LAST_ADMIN":         http.StatusBadRequest,
	"NOT_REVERTIBLE":     http.StatusBadRequest,
	codeValidationError:  http.StatusBadRequest,
}

// writeOnlineConfError переводит ошибку onlineconf в HTTP по reason
func writeOnlineConfError(ctx context.Context, w http.ResponseWriter, op string, err error) {
	st := status.Convert(err)
	for _, detail := range st.Details() {
		info, ok := detail.(*errdetails.ErrorInfo)
		if !ok || info.GetDomain() != onlineConfDomain {
			continue
		}
		code, known := onlineConfStatus[info.GetReason()]
		if !known {
			break
		}
		if info.GetReason() == codeValidationError {
			field := info.GetMetadata()["field"]
			if field == "" {
				field = "value"
			}
			writeError(ctx, w, code, codeValidationError, msgInvalidData, map[string]string{field: st.Message()})
			return
		}
		writeError(ctx, w, code, info.GetReason(), st.Message(), nil)
		return
	}

	switch st.Code() {
	case codes.Unavailable, codes.DeadlineExceeded:
		writeError(ctx, w, http.StatusServiceUnavailable, codeOnlineConfUnavailable, msgOnlineConfUnavailable, nil)
	case codes.Canceled:
		writeError(ctx, w, statusClientClosedRequest, codeRequestCanceled, msgRequestCanceled, nil)
	default:
		slog.ErrorContext(ctx, op, "error", err)
		writeError(ctx, w, http.StatusInternalServerError, codeInternalError, msgInternalError, nil)
	}
}
