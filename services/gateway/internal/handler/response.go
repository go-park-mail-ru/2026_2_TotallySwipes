package handler

import (
	"context"
	"dating-app/services/gateway/internal/handler/dto"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
)

const (
	codeValidationError      = "VALIDATION_ERROR"
	codeEmailAlreadyExists   = "EMAIL_ALREADY_EXISTS"
	codeInvalidCredentials   = "INVALID_CREDENTIALS"
	codeInternalError        = "INTERNAL_SERVER_ERROR"
	codeUnauthorized         = "UNAUTHORIZED"
	codePayloadTooLarge      = "PAYLOAD_TOO_LARGE"
	codeUnsupportedMediaType = "UNSUPPORTED_MEDIA_TYPE"

	msgInternalError = "Внутренняя ошибка сервера"
	msgUnauthorized  = "Необходимо войти заново"
	msgInvalidData   = "Некорректные данные"

	msgInvalidMatchesQuery = "Некорректные параметры списка мэтчей"
)

func writeJSON(ctx context.Context, w http.ResponseWriter, status int, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		slog.ErrorContext(ctx, "marshal response", "error", err)
		status = http.StatusInternalServerError
		body, _ = json.Marshal(dto.ErrorResponse{Error: dto.ErrorBody{Code: codeInternalError, Message: msgInternalError}})
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if _, err := w.Write(body); err != nil {
		slog.ErrorContext(ctx, "write response", "error", err)
	}
}

// writeError отдаёт ошибку; fields - ошибки по полям запроса или nil
func writeError(ctx context.Context, w http.ResponseWriter, status int, code, message string, fields map[string]string) {
	writeJSON(ctx, w, status, dto.ErrorResponse{Error: dto.ErrorBody{Code: code, Message: message, Fields: fields}})
}

// writeChatMediaResponse передаёт медиа от хранилища или формирует ответ об ошибке.
func writeChatMediaResponse(ctx context.Context, w http.ResponseWriter, response *http.Response) {

	switch response.StatusCode {

	case http.StatusOK, http.StatusPartialContent:
		for _, header := range []string{"Content-Type", "Content-Length", "Content-Range"} {
			if value := response.Header.Get(header); value != "" {
				w.Header().Set(header, value)
			}
		}
		w.Header().Set("Accept-Ranges", "bytes")
		w.WriteHeader(response.StatusCode)

		if _, err := io.Copy(w, response.Body); err != nil {
			slog.ErrorContext(ctx, "copy chat media response", "error", err)
		}

	case http.StatusRequestedRangeNotSatisfiable:
		w.Header().Set("Accept-Ranges", "bytes")
		if value := response.Header.Get("Content-Range"); value != "" {
			w.Header().Set("Content-Range", value)
		}
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)

	case http.StatusNotFound:
		writeError(ctx, w, http.StatusNotFound, "MEDIA_NOT_FOUND", "Медиафайл не найден", nil)

	default:
		writeChatServiceError(ctx, w, "download chat media", fmt.Errorf("storage returned status %d", response.StatusCode), true)
	}
}
