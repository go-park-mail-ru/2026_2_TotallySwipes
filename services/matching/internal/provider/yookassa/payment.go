package yookassa

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"dating-app/services/matching/internal/model"
)

const (
	BaseURL                  = "https://api.yookassa.ru/v3"
	maxResponseSize          = 1 << 20
	confirmationTypeRedirect = "redirect"
	idempotenceHeader        = "Idempotence-Key"
)

type PaymentProvider struct {
	client    *http.Client
	baseURL   string
	shopID    string
	secretKey string
}

type money struct {
	Value    string `json:"value"`
	Currency string `json:"currency"`
}

type confirmation struct {
	Type            string `json:"type"`
	ReturnURL       string `json:"return_url,omitempty"`
	ConfirmationURL string `json:"confirmation_url,omitempty"`
}

type paymentMetadata struct {
	LocalPaymentID string `json:"local_payment_id"`
}

type createPaymentRequest struct {
	Amount       money           `json:"amount"`
	Capture      bool            `json:"capture"`
	Confirmation confirmation    `json:"confirmation"`
	Description  string          `json:"description"`
	Metadata     paymentMetadata `json:"metadata"`
}

type paymentResponse struct {
	ID           string              `json:"id"`
	Status       model.PaymentStatus `json:"status"`
	Amount       money               `json:"amount"`
	Confirmation *confirmation       `json:"confirmation"`
	Test         *bool               `json:"test"`
	Paid         *bool               `json:"paid"`
	Metadata     *paymentMetadata    `json:"metadata"`
	Recipient    *paymentRecipient   `json:"recipient"`
}

type paymentRecipient struct {
	AccountID string `json:"account_id"`
}

func NewPaymentProvider(client *http.Client, baseURL, shopID, secretKey string) *PaymentProvider {
	return &PaymentProvider{
		client:    client,
		baseURL:   strings.TrimRight(baseURL, "/"),
		shopID:    shopID,
		secretKey: secretKey,
	}
}

func (p *PaymentProvider) CreatePayment(ctx context.Context, input model.ProviderPaymentInput) (*model.ProviderPayment, error) {

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if input.PaymentID <= 0 || strings.TrimSpace(input.IdempotencyKey) == "" {
		return nil, fmt.Errorf("create yookassa payment: missing payment ID or idempotency key")
	}

	body, err := json.Marshal(createPaymentRequest{
		Amount:       money{Value: input.Amount.Value, Currency: input.Amount.Currency},
		Capture:      true,
		Confirmation: confirmation{Type: confirmationTypeRedirect, ReturnURL: input.ReturnURL},
		Description:  input.Description,
		Metadata:     paymentMetadata{LocalPaymentID: strconv.FormatInt(input.PaymentID, 10)},
	})

	if err != nil {
		return nil, fmt.Errorf("encode yookassa payment: %w", err)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/payments", bytes.NewReader(body))

	if err != nil {
		return nil, fmt.Errorf("create yookassa request: %w", err)
	}

	request.SetBasicAuth(p.shopID, p.secretKey)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set(idempotenceHeader, input.IdempotencyKey)

	response, err := p.client.Do(request)
	if err != nil {

		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		return nil, fmt.Errorf("create yookassa payment: %w", model.ErrPaymentProviderUnavailable)
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= http.StatusInternalServerError {
		return nil, fmt.Errorf("yookassa returned status %d: %w", response.StatusCode, model.ErrPaymentProviderUnavailable)
	}

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("yookassa returned status %d: %w", response.StatusCode, model.ErrPaymentProviderRequestFailed)
	}

	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseSize+1))
	if err != nil {
		return nil, fmt.Errorf("read yookassa payment: %w", model.ErrPaymentProviderUnavailable)
	}

	var payment paymentResponse

	if len(data) > maxResponseSize || json.Unmarshal(data, &payment) != nil {
		return nil, model.ErrInvalidPaymentProviderResponse
	}

	if payment.ID == "" || payment.Amount.Value != input.Amount.Value || payment.Amount.Currency != input.Amount.Currency {
		return nil, model.ErrInvalidPaymentProviderResponse
	}

	confirmationURL, err := paymentConfirmationURL(payment)
	if err != nil {
		return nil, err
	}

	return &model.ProviderPayment{
		ID:     payment.ID,
		Status: payment.Status,
		Amount: model.Money{
			Value:    payment.Amount.Value,
			Currency: payment.Amount.Currency},
		Test:            payment.Test != nil && *payment.Test,
		ConfirmationURL: confirmationURL,
	}, nil
}

func paymentConfirmationURL(payment paymentResponse) (*string, error) {

	switch payment.Status {

	case model.PaymentStatusPending:

		if payment.Confirmation == nil || payment.Confirmation.Type != confirmationTypeRedirect {
			return nil, model.ErrInvalidPaymentProviderResponse
		}

		target, err := url.Parse(payment.Confirmation.ConfirmationURL)

		if err != nil || target.Scheme != "https" || target.Host == "" || target.User != nil {
			return nil, model.ErrInvalidPaymentProviderResponse
		}

		return &payment.Confirmation.ConfirmationURL, nil

	case model.PaymentStatusSucceeded, model.PaymentStatusCanceled:
		return nil, nil

	default:
		return nil, model.ErrInvalidPaymentProviderResponse
	}
}
