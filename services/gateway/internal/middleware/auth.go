package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"dating-app/services/gateway/internal/auth"
	"dating-app/services/gateway/internal/model"
	"dating-app/services/gateway/internal/port"
)

type userIDKey struct{}
type sessionIDKey struct{}
type accessExpiryKey struct{}

func UserIDFromContext(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(userIDKey{}).(int64)
	return id, ok
}

func SessionIDFromContext(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(sessionIDKey{}).(string)
	return id, ok && id != ""
}

func Auth(issuer *auth.JWTIssuer, checker port.AccessChecker) func(http.Handler) http.Handler {
	return authenticate(issuer, checker, false)
}

// OptionalAuth разрешает гостевой запрос, но проверяет сессию при наличии валидного JWT.
func OptionalAuth(issuer *auth.JWTIssuer, checker port.AccessChecker) func(http.Handler) http.Handler {
	return authenticate(issuer, checker, true)
}

func authenticate(issuer *auth.JWTIssuer, checker port.AccessChecker, optional bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

			cookie, err := r.Cookie("access_token")

			if err != nil || cookie.Value == "" {
				if optional {
					next.ServeHTTP(w, r)
				} else {
					writeUnauthorized(w)
				}
				return
			}

			userID, sessionID, expiresAt, err := issuer.ParseWithExpiry(cookie.Value)

			if err != nil {
				if optional {
					next.ServeHTTP(w, r)
				} else if errors.Is(err, auth.ErrAccessTokenExpired) {
					writeAccessError(w, http.StatusUnauthorized, "ACCESS_TOKEN_EXPIRED", "Срок действия access-токена истёк")
				} else {
					writeUnauthorized(w)
				}
				return
			}

			if checker == nil {
				writeAccessError(w, http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "Сервис авторизации временно недоступен")
				return
			}

			if err := checker.CheckAccess(r.Context(), userID, sessionID); err != nil {
				switch {
				case errors.Is(err, model.ErrAccountBlocked):
					writeAccessError(w, http.StatusForbidden, "ACCOUNT_BLOCKED", "Ваш аккаунт заблокирован")
				case errors.Is(err, model.ErrSessionRevoked), errors.Is(err, model.ErrInvalidSession):
					writeAccessError(w, http.StatusUnauthorized, "SESSION_REVOKED", "Сессия отозвана. Войдите заново")
				default:
					writeAccessError(w, http.StatusServiceUnavailable, "AUTH_UNAVAILABLE", "Сервис авторизации временно недоступен")
				}
				return
			}

			ctx := context.WithValue(r.Context(), userIDKey{}, userID)
			ctx = context.WithValue(ctx, sessionIDKey{}, sessionID)
			ctx = context.WithValue(ctx, accessExpiryKey{}, expiresAt)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func writeAccessError(w http.ResponseWriter, code int, reason, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": reason, "message": message}})
}

func writeUnauthorized(w http.ResponseWriter) {
	writeAccessError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Необходима авторизация")
}

func AccessExpiresAtFromContext(ctx context.Context) time.Time {
	value, _ := ctx.Value(accessExpiryKey{}).(time.Time)
	return value
}
