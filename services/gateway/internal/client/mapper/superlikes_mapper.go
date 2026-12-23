package mapper

import (
	"fmt"
	"math"

	"dating-app/services/gateway/internal/model"
	matchpb "dating-app/services/matching/api/gen/go/match/v1"
)

func SuperlikesBalanceFromProto(response *matchpb.GetSuperlikesBalanceResponse) (*model.SuperlikesBalance, error) {

	if response == nil {
		return nil, fmt.Errorf("proto: missing superlikes balance response")
	}

	if response.GetBalance() < 0 || response.GetVersion() < 0 {
		return nil, fmt.Errorf("proto: invalid superlikes balance")
	}

	return &model.SuperlikesBalance{Balance: response.GetBalance(), Version: response.GetVersion()}, nil
}

func PaymentNotificationToProto(notification model.PaymentNotification) *matchpb.HandlePaymentNotificationRequest {

	status := matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_UNSPECIFIED

	switch notification.Status {
	case model.PaymentStatusSucceeded:
		status = matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_SUCCEEDED
	case model.PaymentStatusCanceled:
		status = matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_CANCELED
	}

	return &matchpb.HandlePaymentNotificationRequest{
		Event:             notification.Event,
		ProviderPaymentId: notification.ProviderPaymentID,
		Status:            status,
	}
}

func SuperlikesPriceRequestToProto(quantity int) (*matchpb.GetSuperlikesPriceRequest, error) {

	if quantity < math.MinInt32 || quantity > math.MaxInt32 {
		return nil, fmt.Errorf("proto: superlikes quantity exceeds int32 range")
	}

	return &matchpb.GetSuperlikesPriceRequest{Quantity: int32(quantity)}, nil
}

func CreateSuperlikesPaymentRequestToProto(userID int64, input model.CreateSuperlikesPaymentInput) (*matchpb.CreateSuperlikesPaymentRequest, error) {

	quantity, err := SuperlikesPriceRequestToProto(input.Quantity)

	if err != nil {
		return nil, err
	}

	return &matchpb.CreateSuperlikesPaymentRequest{
		UserId:         userID,
		Quantity:       quantity.GetQuantity(),
		IdempotencyKey: input.IdempotencyKey,
	}, nil
}

func superlikesMoneyFromProto(amount *matchpb.SuperlikesMoney) (model.Money, error) {

	if amount == nil || amount.GetValue() == "" || amount.GetCurrency() == "" {
		return model.Money{}, fmt.Errorf("proto: missing superlikes amount")
	}

	return model.Money{Value: amount.GetValue(), Currency: amount.GetCurrency()}, nil
}

func SuperlikesPriceFromProto(response *matchpb.GetSuperlikesPriceResponse) (*model.SuperlikesPrice, error) {

	if response == nil {
		return nil, fmt.Errorf("proto: missing superlikes price response")
	}

	if response.GetUnitPrice() == "" || response.GetQuantity() <= 0 {
		return nil, fmt.Errorf("proto: invalid superlikes price")
	}

	amount, err := superlikesMoneyFromProto(response.GetAmount())

	if err != nil {
		return nil, err
	}

	return &model.SuperlikesPrice{
		Quantity:  int(response.GetQuantity()),
		UnitPrice: response.GetUnitPrice(),
		Amount:    amount,
	}, nil
}

func SuperlikesPaymentFromProto(payment *matchpb.SuperlikesPayment) (*model.SuperlikesPaymentResult, error) {

	if payment == nil {
		return nil, fmt.Errorf("proto: missing superlikes payment")
	}

	amount, err := superlikesMoneyFromProto(payment.GetAmount())

	if err != nil {
		return nil, err
	}

	var status model.PaymentStatus

	switch payment.GetStatus() {
	case matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_CREATING:
		status = model.PaymentStatusCreating
	case matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_PENDING:
		status = model.PaymentStatusPending
	case matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_SUCCEEDED:
		status = model.PaymentStatusSucceeded
	case matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_CANCELED:
		status = model.PaymentStatusCanceled
	default:
		return nil, fmt.Errorf("proto: invalid superlikes payment status")
	}

	if payment.GetPaymentId() <= 0 || payment.GetQuantity() <= 0 || payment.GetBalance() < 0 || payment.GetBalanceVersion() < 0 {
		return nil, fmt.Errorf("proto: invalid superlikes payment fields")
	}

	return &model.SuperlikesPaymentResult{
		PaymentID:       payment.GetPaymentId(),
		Status:          status,
		Quantity:        int(payment.GetQuantity()),
		Amount:          amount,
		ConfirmationURL: payment.ConfirmationUrl,
		Credited:        payment.GetCredited(),
		Balance:         model.SuperlikesBalance{Balance: payment.GetBalance(), Version: payment.GetBalanceVersion()},
	}, nil
}
