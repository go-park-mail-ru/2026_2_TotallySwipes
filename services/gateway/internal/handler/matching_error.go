package handler

import (
	"context"
	"dating-app/services/gateway/internal/handler/dto"
	"dating-app/services/gateway/internal/model"
	"net/http"
	"strconv"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func matchingAPIError(err error) (apiError, bool) {
	for _, detail := range status.Convert(err).Details() {
		info, ok := detail.(*errdetails.ErrorInfo)
		if !ok || info.GetDomain() != "matching" {
			continue
		}
		result := apiError{code: info.GetReason()}
		switch info.GetReason() {
		case "VALIDATION_ERROR":
			result.status, result.message = http.StatusBadRequest, msgInvalidData
		case "PAYMENT_PROVIDER_UNAVAILABLE", "SUPERLIKES_UNAVAILABLE":
			result.status, result.code, result.message = http.StatusServiceUnavailable, "SUPERLIKES_UNAVAILABLE", "Операция временно недоступна"
		case "PAYMENT_NOT_FOUND":
			result.status, result.message = http.StatusNotFound, "Покупка не найдена"
		case "INSUFFICIENT_SUPERLIKES":
			result.status, result.message = http.StatusConflict, "Недостаточно суперлайков"
		case "MATCH_ALREADY_EXISTS":
			result.status, result.message = http.StatusConflict, "Мэтч уже существует"
		case "IDEMPOTENCY_CONFLICT":
			result.status, result.message = http.StatusConflict, "Ключ операции уже использован с другими параметрами"
		case "PROFILE_REQUIRED":
			result.status, result.message = http.StatusConflict, "Сначала необходимо заполнить анкету"
			if status.Code(err) == codes.PermissionDenied {
				result.status = http.StatusForbidden
			}
		case "LOCATION_REQUIRED":
			result.status, result.message = http.StatusConflict, "Сначала необходимо указать город"
		case "MATCH_NOT_FOUND":
			result.status, result.message = http.StatusNotFound, "Мэтч не найден"
		case "PROFILE_NOT_FOUND":
			result.status, result.message = http.StatusNotFound, "Целевая анкета не найдена или недоступна"
		case "NOT_FOUND":
			result.status, result.message = http.StatusNotFound, "Ресурс не найден или недоступен"
		case "NO_EVENTS":
			result.status, result.message = http.StatusConflict, "Нет подходящих событий"
		case "RESULT_ALREADY_SUBMITTED":
			result.status, result.message = http.StatusConflict, "Результат уже принят. Получите актуальное состояние подбора."
		case "SEARCH_STATE_CONFLICT":
			result.status, result.message = http.StatusConflict, "Подбор уже завершён или отменён"
		case "FEATURE_DISABLED":
			result.status, result.message = http.StatusForbidden, "Подбор мест временно недоступен"
		case "TIMEPAD_TIMEOUT":
			result.status, result.message = http.StatusRequestTimeout, "Сервис подбора событий временно недоступен. Попробуйте позже."
		default:
			continue
		}
		return result, true
	}
	return apiError{}, false
}

func writeMatchingBalanceError(ctx context.Context, w http.ResponseWriter, err error) bool {

	for _, detail := range status.Convert(err).Details() {
		info, ok := detail.(*errdetails.ErrorInfo)

		if !ok || info.GetDomain() != "matching" || info.GetReason() != "INSUFFICIENT_SUPERLIKES" {
			continue
		}

		balance, balanceErr := strconv.ParseInt(info.GetMetadata()["balance"], 10, 64)
		version, versionErr := strconv.ParseInt(info.GetMetadata()["balance_version"], 10, 64)

		if balanceErr != nil || versionErr != nil || balance < 0 || version < 0 {
			return false
		}

		writeJSON(ctx, w, http.StatusConflict, dto.SwipeConflictResponse{
			Error:      dto.ErrorBody{Code: "INSUFFICIENT_SUPERLIKES", Message: "Недостаточно суперлайков"},
			Superlikes: dto.NewSuperlikesBalance(&model.SuperlikesBalance{Balance: balance, Version: version}),
		})
		return true
	}

	return false
}
