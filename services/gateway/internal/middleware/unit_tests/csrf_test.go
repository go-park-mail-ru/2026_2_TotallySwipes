package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"dating-app/services/gateway/internal/middleware"
)

func TestCSRFWebhookExemption(t *testing.T) {

	for _, tc := range []struct {
		method string
		path   string
		want   int
	}{
		{http.MethodPost, "/api/v1/payments/webhook", http.StatusNoContent},
		{http.MethodPut, "/api/v1/payments/webhook", http.StatusForbidden},
		{http.MethodPost, "/api/v1/payments/webhook/", http.StatusForbidden},
		{http.MethodPost, "/api/v1/payments/webhook-extra", http.StatusForbidden},
		{http.MethodPost, "/api/v1/superlikes/payments", http.StatusForbidden},
		{http.MethodPost, "/api/v1/auth/login", http.StatusForbidden},
	} {

		t.Run(tc.method+tc.path, func(t *testing.T) {

			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})
			response := httptest.NewRecorder()
			middleware.CSRF(next).ServeHTTP(response, httptest.NewRequest(tc.method, tc.path, nil))

			if response.Code != tc.want {
				t.Fatalf("got %d, want %d", response.Code, tc.want)
			}
		})
	}
}
