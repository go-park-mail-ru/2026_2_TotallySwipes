package yookassa_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"dating-app/services/matching/internal/model"
	"dating-app/services/matching/internal/provider/yookassa"
)

func paymentInput() model.ProviderPaymentInput {

	return model.ProviderPaymentInput{
		PaymentID:      501,
		Amount:         model.Money{Value: "150.00", Currency: "RUB"},
		IdempotencyKey: "stable-provider-key",
		ReturnURL:      "https://totally-swipes.ru/payments/return?payment_id=501",
		Description:    "Покупка 3 суперлайков",
	}
}

func TestCreatePayment(t *testing.T) {

	input := paymentInput()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {

		shopID, secret, ok := r.BasicAuth()

		if !ok || shopID != "shop" || secret != "secret" {
			t.Error("incorrect basic authentication")
		}

		if r.Method != http.MethodPost || r.URL.Path != "/v3/payments" || r.Header.Get("Idempotence-Key") != input.IdempotencyKey {
			t.Error("incorrect payment request")
		}

		if r.Header.Get("Content-Type") != "application/json" {
			t.Error("incorrect content type")
		}

		var body struct {
			Amount struct {
				Value    string `json:"value"`
				Currency string `json:"currency"`
			} `json:"amount"`
			Capture      bool `json:"capture"`
			Confirmation struct {
				Type      string `json:"type"`
				ReturnURL string `json:"return_url"`
			} `json:"confirmation"`
			Description string            `json:"description"`
			Metadata    map[string]string `json:"metadata"`
		}

		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
		}

		if body.Amount.Value != "150.00" || body.Amount.Currency != "RUB" || !body.Capture ||
			body.Confirmation.Type != "redirect" || body.Confirmation.ReturnURL != input.ReturnURL ||
			body.Metadata["local_payment_id"] != "501" || body.Description != input.Description {
			t.Errorf("unexpected payment body: %+v", body)
		}

		if _, err := fmt.Fprint(w, `{"id":"external-id","status":"pending","amount":{"value":"150.00","currency":"RUB"},"test":true,"confirmation":{"type":"redirect","confirmation_url":"https://yookassa.ru/checkout/example"}}`); err != nil {
			t.Errorf("write test response: %v", err)
		}
	}))
	defer server.Close()

	provider := yookassa.NewPaymentProvider(server.Client(), server.URL+"/v3", "shop", "secret")
	result, err := provider.CreatePayment(context.Background(), input)

	if err != nil {
		t.Fatal(err)
	}

	if result.ID != "external-id" || result.Status != model.PaymentStatusPending || !result.Test ||
		result.ConfirmationURL == nil || *result.ConfirmationURL != "https://yookassa.ru/checkout/example" {
		t.Fatalf("unexpected payment: %+v", result)
	}
}

func TestCreatePaymentErrors(t *testing.T) {

	cases := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{name: "unauthorized", status: http.StatusUnauthorized, want: model.ErrPaymentProviderRequestFailed},
		{name: "unavailable", status: http.StatusInternalServerError, want: model.ErrPaymentProviderUnavailable},
		{name: "rate limited", status: http.StatusTooManyRequests, want: model.ErrPaymentProviderUnavailable},
		{name: "invalid JSON", status: http.StatusOK, body: `{`, want: model.ErrInvalidPaymentProviderResponse},
		{name: "wrong amount", status: http.StatusOK, body: `{"id":"id","status":"succeeded","amount":{"value":"1.00","currency":"RUB"}}`, want: model.ErrInvalidPaymentProviderResponse},
		{name: "missing redirect", status: http.StatusOK, body: `{"id":"id","status":"pending","amount":{"value":"150.00","currency":"RUB"}}`, want: model.ErrInvalidPaymentProviderResponse},
	}

	for _, item := range cases {

		t.Run(item.name, func(t *testing.T) {

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(item.status)
				if _, err := fmt.Fprint(w, item.body); err != nil {
					t.Errorf("write test response: %v", err)
				}
			}))
			defer server.Close()

			provider := yookassa.NewPaymentProvider(server.Client(), server.URL, "shop", "secret")
			_, err := provider.CreatePayment(context.Background(), paymentInput())

			if !errors.Is(err, item.want) {
				t.Fatalf("got %v, want %v", err, item.want)
			}
		})
	}
}

func TestCreatePaymentCanceled(t *testing.T) {

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	provider := yookassa.NewPaymentProvider(http.DefaultClient, yookassa.BaseURL, "shop", "secret")
	_, err := provider.CreatePayment(ctx, paymentInput())

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v, want context cancellation", err)
	}
}
