package handler_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"dating-app/services/gateway/internal/handler"
	"dating-app/services/gateway/internal/middleware"
	"dating-app/services/gateway/internal/model"
)

type paymentCreateFunc func(context.Context, int64, model.CreateSuperlikesPaymentInput) (*model.SuperlikesPaymentResult, bool, error)

func (f paymentCreateFunc) CreatePayment(ctx context.Context, userID int64, input model.CreateSuperlikesPaymentInput) (*model.SuperlikesPaymentResult, bool, error) {

	return f(ctx, userID, input)
}

func (f paymentCreateFunc) GetBalance(context.Context, int64) (*model.SuperlikesBalance, error) {

	return &model.SuperlikesBalance{}, nil
}

func TestCreateSuperlikesPayment(t *testing.T) {

	const key = "10a981cb-b280-421c-b582-fb9fc67f5171"

	for _, tc := range []struct {
		name          string
		created       bool
		paymentStatus model.PaymentStatus
		status        int
	}{
		{name: "new", created: true, paymentStatus: model.PaymentStatusPending, status: http.StatusCreated},
		{name: "repeated", paymentStatus: model.PaymentStatusPending, status: http.StatusOK},
		{name: "creating", created: true, paymentStatus: model.PaymentStatusCreating, status: http.StatusAccepted},
	} {

		t.Run(tc.name, func(t *testing.T) {

			calls := 0
			svc := paymentCreateFunc(func(ctx context.Context, userID int64, input model.CreateSuperlikesPaymentInput) (*model.SuperlikesPaymentResult, bool, error) {

				calls++

				if userID != 42 || input.Quantity != 3 || input.IdempotencyKey != key {
					t.Errorf("unexpected command: user %d, input %+v", userID, input)
				}

				return &model.SuperlikesPaymentResult{
					PaymentID: 501,
					Status:    tc.paymentStatus,
					Quantity:  3,
					Amount:    model.Money{Value: "150.00", Currency: "RUB"},
					Balance:   model.SuperlikesBalance{Balance: 5, Version: 12},
				}, tc.created, nil
			})

			h := handler.NewSuperlikesHandler(svc)
			request := httptest.NewRequest(http.MethodPost, "/api/v1/superlikes/payments", strings.NewReader(`{"quantity":3}`))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Idempotency-Key", key)
			response := httptest.NewRecorder()
			middleware.RequireIdempotencyKey(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				h.CreatePayment(w, r, 42)
			})).ServeHTTP(response, request)

			if calls != 1 || response.Code != tc.status {
				t.Fatalf("calls %d, status %d, body %s", calls, response.Code, response.Body.String())
			}

			var body map[string]any

			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}

			if body["payment_id"] != float64(501) || body["status"] != string(tc.paymentStatus) || body["balance_version"] != float64(12) {
				t.Fatalf("unexpected response: %s", response.Body.String())
			}
		})
	}
}

func TestCreateSuperlikesPaymentRejectsInvalidRequest(t *testing.T) {

	for _, tc := range []struct {
		name    string
		body    string
		withKey bool
	}{
		{name: "no context key", body: `{"quantity":3}`},
		{name: "invalid JSON", body: `{`, withKey: true},
		{name: "missing quantity", body: `{}`, withKey: true},
		{name: "too many", body: `{"quantity":101}`, withKey: true},
		{name: "negative", body: `{"quantity":-1}`, withKey: true},
		{name: "unknown field", body: `{"quantity":3,"amount":1}`, withKey: true},
	} {

		t.Run(tc.name, func(t *testing.T) {

			svc := paymentCreateFunc(func(context.Context, int64, model.CreateSuperlikesPaymentInput) (*model.SuperlikesPaymentResult, bool, error) {
				t.Error("invalid request reached service")
				return nil, false, nil
			})

			h := handler.NewSuperlikesHandler(svc)
			var endpoint http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				h.CreatePayment(w, r, 42)
			})

			if tc.withKey {
				endpoint = middleware.RequireIdempotencyKey(endpoint)
			}

			request := httptest.NewRequest(http.MethodPost, "/api/v1/superlikes/payments", strings.NewReader(tc.body))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Idempotency-Key", "10a981cb-b280-421c-b582-fb9fc67f5171")
			response := httptest.NewRecorder()
			endpoint.ServeHTTP(response, request)

			if response.Code != http.StatusBadRequest {
				t.Fatalf("status %d, body %s", response.Code, response.Body.String())
			}
		})
	}
}

func (s paymentCreateFunc) CalculatePrice(context.Context, int) (*model.SuperlikesPrice, error) {
	panic("unexpected CalculatePrice call")
}

func (s paymentCreateFunc) GetPayment(context.Context, int64, int64) (*model.SuperlikesPaymentResult, error) {
	panic("unexpected GetPayment call")
}
