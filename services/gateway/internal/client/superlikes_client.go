package client

import (
	"context"
	"fmt"

	"dating-app/services/gateway/internal/client/mapper"
	"dating-app/services/gateway/internal/model"
	matchpb "dating-app/services/matching/api/gen/go/match/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type SuperlikesAdapter struct {
	client matchpb.MatchServiceClient
}

func NewSuperlikesAdapter(client matchpb.MatchServiceClient) *SuperlikesAdapter {
	return &SuperlikesAdapter{client: client}
}

func (a *SuperlikesAdapter) GetBalance(ctx context.Context, userID int64) (*model.SuperlikesBalance, error) {

	response, err := a.client.GetSuperlikesBalance(ctx, &matchpb.GetSuperlikesBalanceRequest{UserId: userID})

	if err != nil {
		return nil, superlikesRequestError(err)
	}

	return mapper.SuperlikesBalanceFromProto(response)
}

func (a *SuperlikesAdapter) HandlePaymentNotification(ctx context.Context, notification model.PaymentNotification) error {

	response, err := a.client.HandlePaymentNotification(ctx, mapper.PaymentNotificationToProto(notification))

	if err != nil {
		return err
	}

	if response == nil {
		return fmt.Errorf("proto: missing payment notification response")
	}

	return nil
}

func (a *SuperlikesAdapter) CalculatePrice(ctx context.Context, quantity int) (*model.SuperlikesPrice, error) {

	request, err := mapper.SuperlikesPriceRequestToProto(quantity)

	if err != nil {
		return nil, superlikesRequestError(err)
	}

	response, err := a.client.GetSuperlikesPrice(ctx, request)

	if err != nil {
		return nil, superlikesRequestError(err)
	}

	return mapper.SuperlikesPriceFromProto(response)
}

func (a *SuperlikesAdapter) CreatePayment(ctx context.Context, userID int64, input model.CreateSuperlikesPaymentInput) (*model.SuperlikesPaymentResult, bool, error) {

	request, err := mapper.CreateSuperlikesPaymentRequestToProto(userID, input)

	if err != nil {
		return nil, false, superlikesRequestError(err)
	}

	response, err := a.client.CreateSuperlikesPayment(ctx, request)

	if err != nil {
		return nil, false, superlikesRequestError(err)
	}

	if response == nil {
		return nil, false, fmt.Errorf("proto: missing create superlikes payment response")
	}

	payment, err := mapper.SuperlikesPaymentFromProto(response.GetPayment())

	if err != nil {
		return nil, false, superlikesRequestError(err)
	}

	return payment, response.GetCreated(), nil
}

func (a *SuperlikesAdapter) GetPayment(ctx context.Context, userID, paymentID int64) (*model.SuperlikesPaymentResult, error) {

	response, err := a.client.GetSuperlikesPayment(ctx, &matchpb.GetSuperlikesPaymentRequest{UserId: userID, PaymentId: paymentID})

	if err != nil {
		return nil, superlikesRequestError(err)
	}

	if response == nil {
		return nil, fmt.Errorf("proto: missing get superlikes payment response")
	}

	return mapper.SuperlikesPaymentFromProto(response.GetPayment())
}

func superlikesRequestError(err error) error {

	if code := status.Code(err); code == codes.Unavailable || code == codes.DeadlineExceeded {
		return fmt.Errorf("%w: %w", model.ErrSuperlikesUnavailable, err)
	}

	return err
}
