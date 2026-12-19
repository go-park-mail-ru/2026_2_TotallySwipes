package yookassa

import (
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

func (p *PaymentProvider) GetPayment(ctx context.Context, providerPaymentID string) (*model.ProviderPayment, error) {

	if strings.TrimSpace(providerPaymentID) == "" {
		return nil, model.ErrInvalidPaymentNotification
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		p.baseURL+"/payments/"+url.PathEscape(providerPaymentID), nil)

	if err != nil {
		return nil, fmt.Errorf("create yookassa get payment request: %w", err)
	}

	request.SetBasicAuth(p.shopID, p.secretKey)
	request.Header.Set("Accept", "application/json")
	response, err := p.client.Do(request)

	if err != nil {
		return nil, model.ErrPaymentProviderUnavailable
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusNotFound {
		return nil, model.ErrInvalidPaymentNotification
	}

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get yookassa payment returned status %d: %w", response.StatusCode, model.ErrPaymentProviderUnavailable)
	}

	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponseSize+1))
	if err != nil {
		return nil, model.ErrPaymentProviderUnavailable
	}

	var payment paymentResponse
	if len(data) > maxResponseSize || json.Unmarshal(data, &payment) != nil {
		return nil, model.ErrInvalidPaymentProviderResponse
	}

	if payment.ID != providerPaymentID || payment.Paid == nil || payment.Test == nil ||
		payment.Amount.Value == "" || payment.Amount.Currency == "" || payment.Metadata == nil || payment.Recipient == nil {
		return nil, model.ErrInvalidPaymentProviderResponse
	}

	if payment.Recipient.AccountID != p.shopID || *payment.Test != strings.HasPrefix(p.secretKey, "test_") {
		return nil, model.ErrInvalidPaymentNotification
	}

	localID, err := strconv.ParseInt(payment.Metadata.LocalPaymentID, 10, 64)
	if err != nil || localID <= 0 {
		return nil, model.ErrInvalidPaymentNotification
	}

	switch payment.Status {
	case model.PaymentStatusSucceeded, model.PaymentStatusCanceled, model.PaymentStatusPending:
	default:
		return nil, model.ErrInvalidPaymentProviderResponse
	}

	return &model.ProviderPayment{
		ID:             payment.ID,
		Status:         payment.Status,
		Amount:         model.Money{Value: payment.Amount.Value, Currency: payment.Amount.Currency},
		Test:           *payment.Test,
		Paid:           *payment.Paid,
		LocalPaymentID: localID,
	}, nil
}
