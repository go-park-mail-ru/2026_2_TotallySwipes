package middleware_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dating-app/services/gateway/internal/middleware"
)

func TestRequireIdempotencyKey(t *testing.T) {

	const key = "10a981cb-b280-421c-b582-fb9fc67f5171"

	for _, tc := range []struct {
		name   string
		values []string
		valid  bool
	}{
		{name: "valid", values: []string{key}, valid: true},
		{name: "uppercase", values: []string{strings.ToUpper(key)}, valid: true},
		{name: "missing"},
		{name: "empty", values: []string{""}},
		{name: "whitespace", values: []string{" "}},
		{name: "invalid", values: []string{"not-a-uuid"}},
		{name: "noncanonical", values: []string{strings.ReplaceAll(key, "-", "")}},
		{name: "repeated", values: []string{key, key}},
		{name: "combined", values: []string{key + ", " + key}},
	} {

		t.Run(tc.name, func(t *testing.T) {

			request := httptest.NewRequest(http.MethodPost, "/api/v1/superlikes/payments", nil)

			for _, value := range tc.values {
				request.Header.Add("Idempotency-Key", value)
			}

			called := false
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

				called = true
				got, ok := middleware.IdempotencyKeyFromContext(r.Context())

				if !ok || got != key {
					t.Errorf("unexpected context key: %q, present: %v", got, ok)
				}

				w.WriteHeader(http.StatusNoContent)
			})

			response := httptest.NewRecorder()
			middleware.RequireIdempotencyKey(next).ServeHTTP(response, request)

			if tc.valid {

				if !called || response.Code != http.StatusNoContent {
					t.Fatalf("valid request rejected: status %d", response.Code)
				}

				return
			}

			if called || response.Code != http.StatusBadRequest || response.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("unexpected rejection: status %d, handler called: %v", response.Code, called)
			}

			var body struct {
				Error struct {
					Code    string            `json:"code"`
					Message string            `json:"message"`
					Fields  map[string]string `json:"fields"`
				} `json:"error"`
			}

			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}

			if body.Error.Code != "VALIDATION_ERROR" || body.Error.Message == "" || body.Error.Fields["Idempotency-Key"] == "" {
				t.Fatalf("unexpected error: %s", response.Body.String())
			}
		})
	}
}

func TestIdempotencyKeyMissingFromContext(t *testing.T) {

	if key, ok := middleware.IdempotencyKeyFromContext(context.Background()); ok || key != "" {
		t.Fatalf("unexpected key: %q", key)
	}
}

func TestCORSAllowsIdempotencyKey(t *testing.T) {

	request := httptest.NewRequest(http.MethodOptions, "/api/v1/superlikes/payments", nil)
	request.Header.Set("Origin", "https://totally-swipes.ru")
	request.Header.Set("Access-Control-Request-Method", http.MethodPost)
	request.Header.Set("Access-Control-Request-Headers", "content-type, x-csrf-token, idempotency-key")
	response := httptest.NewRecorder()
	next := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("preflight must not reach payment handler")
	})

	middleware.CORS([]string{"https://totally-swipes.ru"})(middleware.RequireIdempotencyKey(next)).ServeHTTP(response, request)

	if response.Code != http.StatusNoContent || !strings.Contains(response.Header().Get("Access-Control-Allow-Headers"), "Idempotency-Key") {
		t.Fatalf("preflight rejected: status %d, headers %v", response.Code, response.Header())
	}
}
