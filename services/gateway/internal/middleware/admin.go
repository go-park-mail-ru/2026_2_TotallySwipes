package middleware

import (
	"context"
	"log/slog"
	"net/http"
)

type AdminChecker interface {
	IsAdmin(ctx context.Context, userID int64) (bool, error)
}

// RequireAdmin пропускает только админов OnlineConf; ставится после Auth, права проверяются на каждый запрос
func RequireAdmin(checker AdminChecker) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")

			userID, ok := UserIDFromContext(r.Context())
			if !ok {
				writeUnauthorized(w)
				return
			}
			isAdmin, err := checker.IsAdmin(r.Context(), userID)
			if err != nil {
				slog.ErrorContext(r.Context(), "check onlineconf admin", "error", err)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"error":{"code":"ONLINECONF_UNAVAILABLE","message":"Сервис настроек временно недоступен"}}`))
				return
			}
			if !isAdmin {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte(`{"error":{"code":"FORBIDDEN","message":"Нет доступа к админке"}}`))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
