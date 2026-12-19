package yookassa_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"dating-app/services/matching/internal/model"
	"dating-app/services/matching/internal/provider/yookassa"
)

func verifiedPaymentBody() map[string]any {

	return map[string]any{
		"id": "remote-id", "status": "succeeded", "paid": true, "test": true,
		"amount":    map[string]string{"value": "150.00", "currency": "RUB"},
		"recipient": map[string]string{"account_id": "shop"},
		"metadata":  map[string]string{"local_payment_id": "501"},
	}
}

func TestGetPayment(t *testing.T) {

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		shop, secret, ok := r.BasicAuth()

		if !ok || shop != "shop" || secret != "test_secret" || r.Method != http.MethodGet || r.URL.Path != "/v3/payments/remote-id" {
			t.Error("invalid verification request")
		}

		if r.Header.Get("Idempotence-Key") != "" {
			t.Error("GET must not send an idempotency key")
		}

		_ = json.NewEncoder(w).Encode(verifiedPaymentBody())
	}))
	defer server.Close()
	provider := yookassa.NewPaymentProvider(server.Client(), server.URL+"/v3", "shop", "test_secret")
	payment, err := provider.GetPayment(context.Background(), "remote-id")

	if err != nil || payment.ID != "remote-id" || payment.LocalPaymentID != 501 ||
		!payment.Test || !payment.Paid || payment.Status != model.PaymentStatusSucceeded || payment.Amount.Value != "150.00" {
		t.Fatalf("unexpected payment: %+v, %v", payment, err)
	}
}

func TestGetPaymentRejectsInvalidResponse(t *testing.T) {

	for _, tc := range []struct {
		name   string
		change func(map[string]any)
		want   error
	}{
		{name: "wrong external ID", change: func(body map[string]any) { body["id"] = "other" }, want: model.ErrInvalidPaymentProviderResponse},
		{name: "wrong shop", change: func(body map[string]any) { body["recipient"] = map[string]string{"account_id": "other"} }, want: model.ErrInvalidPaymentNotification},
		{name: "wrong mode", change: func(body map[string]any) { body["test"] = false }, want: model.ErrInvalidPaymentNotification},
		{name: "missing paid", change: func(body map[string]any) { delete(body, "paid") }, want: model.ErrInvalidPaymentProviderResponse},
		{name: "missing test mode", change: func(body map[string]any) { delete(body, "test") }, want: model.ErrInvalidPaymentProviderResponse},
		{name: "missing metadata", change: func(body map[string]any) { delete(body, "metadata") }, want: model.ErrInvalidPaymentProviderResponse},
		{name: "bad local ID", change: func(body map[string]any) { body["metadata"] = map[string]string{"local_payment_id": "invalid"} }, want: model.ErrInvalidPaymentNotification},
	} {

		t.Run(tc.name, func(t *testing.T) {

			body := verifiedPaymentBody()
			tc.change(body)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewEncoder(w).Encode(body)
			}))
			defer server.Close()
			provider := yookassa.NewPaymentProvider(server.Client(), server.URL, "shop", "test_secret")
			_, err := provider.GetPayment(context.Background(), "remote-id")

			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestGetPaymentHTTPFailure(t *testing.T) {

	for _, code := range []int{http.StatusNotFound, http.StatusUnauthorized, http.StatusTooManyRequests, http.StatusInternalServerError} {

		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(code)
		}))
		provider := yookassa.NewPaymentProvider(server.Client(), server.URL, "shop", "test_secret")
		_, err := provider.GetPayment(context.Background(), "remote-id")
		server.Close()
		want := model.ErrPaymentProviderUnavailable

		if code == http.StatusNotFound {
			want = model.ErrInvalidPaymentNotification
		}

		if !errors.Is(err, want) {
			t.Fatalf("status %d: got %v, want %v", code, err, want)
		}
	}
}
