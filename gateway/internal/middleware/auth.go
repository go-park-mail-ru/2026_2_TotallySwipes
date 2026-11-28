package middleware

import (
	"context"
	"net/http"

	"dating-app/gateway/internal/auth"
)

type userIDKey struct{}

func UserIDFromContext(ctx context.Context) (int64, bool) {
	id, ok := ctx.Value(userIDKey{}).(int64)
	return id, ok
}

func Auth(issuer *auth.JWTIssuer) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie("access_token")

			if err != nil || cookie.Value == "" {
				writeUnauthorized(w)
				return
			}

			userID, _, err := issuer.Parse(cookie.Value)

			if err != nil {
				writeUnauthorized(w)
				return
			}

			ctx := context.WithValue(r.Context(), userIDKey{}, userID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// OptionalAuth кладёт ID пользователя в контекст, если токен валиден, иначе пропускает как гостя
func OptionalAuth(issuer *auth.JWTIssuer) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if cookie, err := r.Cookie("access_token"); err == nil && cookie.Value != "" {
				if userID, _, err := issuer.Parse(cookie.Value); err == nil {
					r = r.WithContext(context.WithValue(r.Context(), userIDKey{}, userID))
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = w.Write([]byte(`{"error":{"code":"UNAUTHORIZED","message":"Необходима авторизация"}}`))
}
