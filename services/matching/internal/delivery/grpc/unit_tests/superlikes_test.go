package grpc_test

import (
	"context"
	"testing"

	matchpb "dating-app/services/matching/api/gen/go/match/v1"
	delivery "dating-app/services/matching/internal/delivery/grpc"
	"dating-app/services/matching/internal/model"
	"go.uber.org/mock/gomock"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestSuperlikesDelivery(t *testing.T) {

	ctx := context.Background()
	ctrl := gomock.NewController(t)
	svc := NewMockSuperlikesService(ctrl)
	h := delivery.NewMatchHandler(nil, nil, nil, nil, svc)
	amount := model.Money{Value: "150.00", Currency: "RUB"}
	svc.EXPECT().CalculatePrice(gomock.Any(), 3).Return(&model.SuperlikesPrice{Quantity: 3, UnitPrice: "50.00", Amount: amount}, nil)
	price, err := h.GetSuperlikesPrice(ctx, &matchpb.GetSuperlikesPriceRequest{Quantity: 3})

	if err != nil || price.GetQuantity() != 3 || price.GetUnitPrice() != "50.00" || price.GetAmount().GetValue() != "150.00" {
		t.Fatalf("unexpected price: %v, %v", price, err)
	}

	key := "10a981cb-b280-421c-b582-fb9fc67f5171"
	link := "https://yookassa.ru/checkout/example"
	payment := &model.SuperlikesPaymentResult{
		PaymentID: 501, Status: model.PaymentStatusPending, Quantity: 3, Amount: amount,
		ConfirmationURL: &link, Balance: model.SuperlikesBalance{Balance: 5, Version: 12},
	}
	svc.EXPECT().CreatePayment(gomock.Any(), int64(42), model.CreateSuperlikesPaymentInput{Quantity: 3, IdempotencyKey: key}).Return(payment, true, nil)
	created, err := h.CreateSuperlikesPayment(ctx, &matchpb.CreateSuperlikesPaymentRequest{UserId: 42, Quantity: 3, IdempotencyKey: key})

	if err != nil || !created.GetCreated() || created.GetPayment().GetPaymentId() != 501 ||
		created.GetPayment().GetConfirmationUrl() != link || created.GetPayment().GetBalanceVersion() != 12 ||
		created.GetPayment().GetStatus() != matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_PENDING {
		t.Fatalf("unexpected created payment: %v, %v", created, err)
	}

	for _, state := range []struct {
		model model.PaymentStatus
		proto matchpb.SuperlikesPaymentStatus
	}{
		{model.PaymentStatusCreating, matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_CREATING},
		{model.PaymentStatusSucceeded, matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_SUCCEEDED},
		{model.PaymentStatusCanceled, matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_CANCELED},
	} {

		payment.Status = state.model
		payment.ConfirmationURL = nil
		payment.Credited = state.model == model.PaymentStatusSucceeded
		svc.EXPECT().GetPayment(gomock.Any(), int64(42), int64(501)).Return(payment, nil)
		response, err := h.GetSuperlikesPayment(ctx, &matchpb.GetSuperlikesPaymentRequest{UserId: 42, PaymentId: 501})

		if err != nil || response.GetPayment().GetStatus() != state.proto || response.GetPayment().ConfirmationUrl != nil || response.GetPayment().GetCredited() != payment.Credited {
			t.Fatalf("unexpected payment: %v, %v", response, err)
		}
	}
}

func TestSuperlikesDeliveryErrors(t *testing.T) {

	ctrl := gomock.NewController(t)
	svc := NewMockSuperlikesService(ctrl)
	h := delivery.NewMatchHandler(nil, nil, nil, nil, svc)
	ctx := context.Background()

	svc.EXPECT().CalculatePrice(gomock.Any(), 101).Return(nil, model.ErrInvalidAmountSuperlikes)
	_, err := h.GetSuperlikesPrice(ctx, &matchpb.GetSuperlikesPriceRequest{Quantity: 101})

	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected InvalidArgument, got %v", err)
	}

	svc.EXPECT().CreatePayment(gomock.Any(), int64(42), gomock.Any()).Return(nil, false, model.ErrPaymentProviderUnavailable)
	_, err = h.CreateSuperlikesPayment(ctx, &matchpb.CreateSuperlikesPaymentRequest{UserId: 42})

	if status.Code(err) != codes.Unavailable {
		t.Fatalf("expected Unavailable, got %v", err)
	}

	for _, call := range []func() error{
		func() error { _, err := h.GetSuperlikesPrice(ctx, nil); return err },
		func() error { _, err := h.CreateSuperlikesPayment(ctx, nil); return err },
		func() error { _, err := h.GetSuperlikesPayment(ctx, nil); return err },
	} {

		if err := call(); status.Code(err) != codes.InvalidArgument {
			t.Fatalf("expected InvalidArgument for nil request, got %v", err)
		}
	}
}

func TestSuperlikesBalanceDelivery(t *testing.T) {

	ctrl := gomock.NewController(t)
	svc := NewMockSuperlikesService(ctrl)
	h := delivery.NewMatchHandler(nil, nil, nil, nil, svc)
	ctx := context.Background()

	for _, balance := range []model.SuperlikesBalance{{Balance: 5, Version: 12}, {}} {

		svc.EXPECT().GetBalance(gomock.Any(), int64(42)).Return(&balance, nil)
		response, err := h.GetSuperlikesBalance(ctx, &matchpb.GetSuperlikesBalanceRequest{UserId: 42})

		if err != nil || response == nil || response.GetBalance() != balance.Balance || response.GetVersion() != balance.Version {
			t.Fatalf("unexpected response: %v, %v", response, err)
		}
	}

	if _, err := h.GetSuperlikesBalance(ctx, nil); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected invalid request: %v", err)
	}

	svc.EXPECT().GetBalance(gomock.Any(), int64(0)).Return(nil, model.ErrInvalidPaymentRequest)

	if _, err := h.GetSuperlikesBalance(ctx, &matchpb.GetSuperlikesBalanceRequest{}); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("expected invalid user: %v", err)
	}
}

func TestSwipeDeliveryKeyAndBalanceError(t *testing.T) {

	ctrl := gomock.NewController(t)
	swipes := NewMockSwipeService(ctrl)
	h := delivery.NewMatchHandler(nil, nil, swipes, nil, nil)
	key := "10a981cb-b280-421c-b582-fb9fc67f5171"
	swipes.EXPECT().Swipe(gomock.Any(), &model.Swipe{AuthorID: 1, TargetID: 2, Action: model.SwipeSuperLike, IdempotencyKey: key}).
		Return(nil, &model.InsufficientSuperlikesError{Balance: model.SuperlikesBalance{Balance: 0, Version: 13}})
	_, err := h.Swipe(context.Background(), &matchpb.SwipeRequest{UserId: 1, TargetUserId: 2, Action: matchpb.SwipeAction_SWIPE_ACTION_SUPER_LIKE, IdempotencyKey: key})

	if status.Code(err) != codes.FailedPrecondition {
		t.Fatalf("wrong error: %v", err)
	}

	found := false

	for _, detail := range status.Convert(err).Details() {

		if info, ok := detail.(*errdetails.ErrorInfo); ok && info.GetReason() == "INSUFFICIENT_SUPERLIKES" {
			found = info.GetMetadata()["balance"] == "0" && info.GetMetadata()["balance_version"] == "13"
		}
	}

	if !found {
		t.Fatalf("missing wallet snapshot: %v", err)
	}
}
