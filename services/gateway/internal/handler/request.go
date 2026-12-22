package handler

import (
	"dating-app/services/gateway/internal/middleware"
	"errors"
	"io"
	"mime"
	"net/http"

	"github.com/mailru/easyjson"
)

const maxRequestBodySize = 1 << 20

// decodeJSON читает один JSON-запрос; при ошибке сам отвечает клиенту.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst easyjson.Unmarshaler) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(r.Context(), w, http.StatusUnsupportedMediaType, codeUnsupportedMediaType, "Требуется Content-Type application/json", nil)
		return false
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodySize)
	data, err := io.ReadAll(r.Body)
	if err == nil {
		err = easyjson.Unmarshal(data, dst)
	}
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		writeError(r.Context(), w, http.StatusRequestEntityTooLarge, codePayloadTooLarge, "Слишком большой запрос", nil)
		return false
	}
	if err != nil {
		writeError(r.Context(), w, http.StatusBadRequest, codeValidationError, "Некорректный JSON", nil)
		return false
	}
	return true
}

// UserHandlerFunc - хендлер защищённой ручки, которому уже передан ID пользователя
type UserHandlerFunc func(w http.ResponseWriter, r *http.Request, userID int64)

// WithUser достаёт ID пользователя, положенный middleware.Auth, и передаёт его в fn
func WithUser(fn UserHandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := middleware.UserIDFromContext(r.Context())
		if !ok {
			writeError(r.Context(), w, http.StatusUnauthorized, codeUnauthorized, "Необходима авторизация", nil)
			return
		}
		fn(w, r, userID)
	}
}
