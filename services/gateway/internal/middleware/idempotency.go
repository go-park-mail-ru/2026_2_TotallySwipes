package middleware

import (
	"context"
	"net/http"
	"strings"

	"dating-app/services/gateway/internal/httpresponse"

	"github.com/google/uuid"
)

const idempotencyHeader = "Idempotency-Key"

type idempotencyKey struct{}

func IdempotencyKeyFromContext(ctx context.Context) (string, bool) {

	key, ok := ctx.Value(idempotencyKey{}).(string)
	return key, ok && key != ""
}

// RequireIdempotencyKey проверяет ключ операции и передаёт его хэндлеру через контекст.
func RequireIdempotencyKey(next http.Handler) http.Handler {

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		values := r.Header.Values(idempotencyHeader)

		if len(values) != 1 || strings.TrimSpace(values[0]) == "" {
			httpresponse.WriteError(r.Context(), w, http.StatusBadRequest, "VALIDATION_ERROR", "Проверьте поля запроса",
				map[string]string{idempotencyHeader: "Передайте один заголовок Idempotency-Key с UUID операции"})
			return
		}

		value := strings.TrimSpace(values[0])
		key, err := uuid.Parse(value)

		if err != nil || !strings.EqualFold(value, key.String()) {
			httpresponse.WriteError(r.Context(), w, http.StatusBadRequest, "VALIDATION_ERROR", "Проверьте поля запроса",
				map[string]string{idempotencyHeader: "Значение Idempotency-Key должно быть UUID"})
			return
		}

		ctx := context.WithValue(r.Context(), idempotencyKey{}, key.String())
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
