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
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type paymentNotificationFunc func(context.Context, model.PaymentNotification) error

func (f paymentNotificationFunc) HandlePaymentNotification(ctx context.Context, notification model.PaymentNotification) error {

	return f(ctx, notification)
}

func TestPaymentWebhook(t *testing.T) {

	for _, tc := range []struct {
		name   string
		err    error
		status int
	}{
		{name: "processed", status: http.StatusOK},
		{name: "invalid payment", err: status.Error(codes.InvalidArgument, "mismatch"), status: http.StatusBadRequest},
		{name: "unavailable", err: status.Error(codes.Unavailable, "unavailable"), status: http.StatusServiceUnavailable},
		{name: "not implemented", err: status.Error(codes.Unimplemented, "not implemented"), status: http.StatusServiceUnavailable},
		{name: "database error", err: status.Error(codes.Internal, "database failed"), status: http.StatusServiceUnavailable},
	} {

		t.Run(tc.name, func(t *testing.T) {

			calls := 0
			svc := paymentNotificationFunc(func(_ context.Context, notification model.PaymentNotification) error {

				calls++

				if notification.Event != model.PaymentEventSucceeded || notification.ProviderPaymentID != "external-id" || notification.Status != model.PaymentStatusSucceeded {
					t.Errorf("unexpected notification: %+v", notification)
				}

				return tc.err
			})
			h := handler.NewPaymentWebhookHandler(svc)
			request := httptest.NewRequest(http.MethodPost, "/api/v1/payments/webhook", strings.NewReader(`{
				"type":"notification","event":"payment.succeeded",
				"object":{"id":"external-id","status":"succeeded","paid":true,
				"amount":{"value":"150.00","currency":"RUB"},"test":true,
				"metadata":{"local_payment_id":"501"},"recipient":{"account_id":"shop"},"extra":123}
			}`))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			middleware.CSRF(http.HandlerFunc(h.Handle)).ServeHTTP(response, request)

			if calls != 1 || response.Code != tc.status {
				t.Fatalf("calls %d, status %d, body %s", calls, response.Code, response.Body.String())
			}

			if tc.status == http.StatusOK && response.Body.Len() != 0 {
				t.Fatal("successful webhook must have no body")
			}

			if tc.status == http.StatusBadRequest {

				var body struct {
					Error struct {
						Code string `json:"code"`
					} `json:"error"`
				}

				if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || body.Error.Code != "INVALID_PAYMENT_NOTIFICATION" {
					t.Fatalf("unexpected error: %s", response.Body.String())
				}
			}
		})
	}
}

func TestPaymentWebhookRejectsInvalidNotification(t *testing.T) {

	for _, body := range []string{
		`{`,
		`null`,
		`{}`,
		`{"type":"notification","event":"payment.succeeded","object":null}`,
		`{"type":"notification","event":"payment.succeeded","object":{"status":"succeeded"}}`,
		`{"type":"notification","event":"payment.succeeded","object":{"id":"id","status":"canceled"}}`,
		`{"type":"notification","event":"payment.pending","object":{"id":"id","status":"pending"}}`,
		`{"type":"notification","event":"payment.canceled","object":{"id":"id","status":"canceled"}} {}`,
	} {

		t.Run(body, func(t *testing.T) {

			h := handler.NewPaymentWebhookHandler(paymentNotificationFunc(func(context.Context, model.PaymentNotification) error {
				t.Error("invalid notification reached Matching")
				return nil
			}))
			request := httptest.NewRequest(http.MethodPost, "/api/v1/payments/webhook", strings.NewReader(body))
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			h.Handle(response, request)

			if response.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d", response.Code)
			}
		})
	}
}

func TestPaymentWebhookCanceled(t *testing.T) {

	calls := 0
	h := handler.NewPaymentWebhookHandler(paymentNotificationFunc(func(_ context.Context, notification model.PaymentNotification) error {

		calls++

		if notification.Status != model.PaymentStatusCanceled || notification.Event != model.PaymentEventCanceled {
			t.Errorf("unexpected canceled notification: %+v", notification)
		}

		return nil
	}))
	request := httptest.NewRequest(http.MethodPost, "/api/v1/payments/webhook", strings.NewReader(`{"type":"notification","event":"payment.canceled","object":{"id":"id","status":"canceled"}}`))
	request.Header.Set("Content-Type", "application/json; charset=utf-8")
	response := httptest.NewRecorder()
	h.Handle(response, request)

	if calls != 1 || response.Code != http.StatusOK {
		t.Fatalf("unexpected response: %d", response.Code)
	}
}
