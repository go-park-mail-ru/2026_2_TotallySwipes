package client_test

import (
	"context"
	"errors"
	"testing"

	"dating-app/services/gateway/internal/client"
	"dating-app/services/gateway/internal/handler"
	"dating-app/services/gateway/internal/model"
	matchpb "dating-app/services/matching/api/gen/go/match/v1"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

var _ handler.SuperlikesService = (*client.SuperlikesAdapter)(nil)

func TestSuperlikesAdapter(t *testing.T) {

	ctrl := gomock.NewController(t)
	rpc := NewMockMatchServiceClient(ctrl)
	a := client.NewSuperlikesAdapter(rpc)
	ctx := context.Background()
	amount := &matchpb.SuperlikesMoney{Value: "150.00", Currency: "RUB"}
	rpc.EXPECT().GetSuperlikesPrice(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, request *matchpb.GetSuperlikesPriceRequest, _ ...any) (*matchpb.GetSuperlikesPriceResponse, error) {

		if request.GetQuantity() != 3 {
			t.Errorf("unexpected quantity: %d", request.GetQuantity())
		}

		return &matchpb.GetSuperlikesPriceResponse{Quantity: 3, UnitPrice: "50.00", Amount: amount}, nil
	})
	price, err := a.CalculatePrice(ctx, 3)

	if err != nil || price.UnitPrice != "50.00" || price.Amount.Value != "150.00" {
		t.Fatalf("unexpected price: %v, %v", price, err)
	}

	key := "10a981cb-b280-421c-b582-fb9fc67f5171"
	link := "https://yookassa.ru/checkout/example"
	payment := &matchpb.SuperlikesPayment{
		PaymentId: 501, Status: matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_PENDING,
		Quantity: 3, Amount: amount, ConfirmationUrl: &link, Balance: 5, BalanceVersion: 12,
	}
	rpc.EXPECT().CreateSuperlikesPayment(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, request *matchpb.CreateSuperlikesPaymentRequest, _ ...any) (*matchpb.CreateSuperlikesPaymentResponse, error) {

		want := &matchpb.CreateSuperlikesPaymentRequest{UserId: 42, Quantity: 3, IdempotencyKey: key}

		if !proto.Equal(request, want) {
			t.Errorf("unexpected payment request: %v", request)
		}

		return &matchpb.CreateSuperlikesPaymentResponse{Payment: payment, Created: true}, nil
	})
	result, created, err := a.CreatePayment(ctx, 42, model.CreateSuperlikesPaymentInput{Quantity: 3, IdempotencyKey: key})

	if err != nil || !created || result.PaymentID != 501 || result.Status != model.PaymentStatusPending || result.ConfirmationURL == nil || *result.ConfirmationURL != link || result.Balance.Version != 12 {
		t.Fatalf("unexpected payment: %v, %v", result, err)
	}

	rpc.EXPECT().GetSuperlikesPayment(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, request *matchpb.GetSuperlikesPaymentRequest, _ ...any) (*matchpb.GetSuperlikesPaymentResponse, error) {

		if request.GetUserId() != 42 || request.GetPaymentId() != 501 {
			t.Errorf("unexpected get payment request: %v", request)
		}

		return &matchpb.GetSuperlikesPaymentResponse{Payment: payment}, nil
	})
	result, err = a.GetPayment(ctx, 42, 501)

	if err != nil || result.PaymentID != 501 {
		t.Fatalf("unexpected payment: %v, %v", result, err)
	}
}

func TestSuperlikesAdapterErrors(t *testing.T) {

	ctrl := gomock.NewController(t)
	rpc := NewMockMatchServiceClient(ctrl)
	a := client.NewSuperlikesAdapter(rpc)
	ctx := context.Background()
	want := errors.New("RPC failed")
	rpc.EXPECT().CreateSuperlikesPayment(gomock.Any(), gomock.Any()).Return(nil, want)
	_, _, err := a.CreatePayment(ctx, 42, model.CreateSuperlikesPaymentInput{Quantity: 3})

	if !errors.Is(err, want) {
		t.Fatalf("RPC error lost: %v", err)
	}

	rpc.EXPECT().GetSuperlikesPayment(gomock.Any(), gomock.Any()).Return(&matchpb.GetSuperlikesPaymentResponse{}, nil)

	if _, err := a.GetPayment(ctx, 42, 501); err == nil {
		t.Fatal("missing payment must be rejected")
	}

	rpc.EXPECT().GetSuperlikesPrice(gomock.Any(), gomock.Any()).Return(nil, nil)

	if _, err := a.CalculatePrice(ctx, 3); err == nil {
		t.Fatal("missing price must be rejected")
	}
}

func TestPaymentNotificationAdapter(t *testing.T) {

	ctrl := gomock.NewController(t)
	rpc := NewMockMatchServiceClient(ctrl)
	a := client.NewSuperlikesAdapter(rpc)
	notification := model.PaymentNotification{Event: model.PaymentEventSucceeded, ProviderPaymentID: "remote-id", Status: model.PaymentStatusSucceeded}
	rpc.EXPECT().HandlePaymentNotification(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, request *matchpb.HandlePaymentNotificationRequest, _ ...any) (*matchpb.HandlePaymentNotificationResponse, error) {

		if request.GetEvent() != notification.Event || request.GetProviderPaymentId() != notification.ProviderPaymentID ||
			request.GetStatus() != matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_SUCCEEDED {
			t.Errorf("unexpected notification request: %v", request)
		}

		return &matchpb.HandlePaymentNotificationResponse{}, nil
	})

	if err := a.HandlePaymentNotification(context.Background(), notification); err != nil {
		t.Fatal(err)
	}

	want := errors.New("notification RPC failed")
	rpc.EXPECT().HandlePaymentNotification(gomock.Any(), gomock.Any()).Return(nil, want)

	if err := a.HandlePaymentNotification(context.Background(), notification); !errors.Is(err, want) {
		t.Fatalf("RPC error lost: %v", err)
	}
}

func TestSuperlikesBalanceAdapter(t *testing.T) {

	ctrl := gomock.NewController(t)
	rpc := NewMockMatchServiceClient(ctrl)
	a := client.NewSuperlikesAdapter(rpc)

	for _, tc := range []struct {
		name     string
		response *matchpb.GetSuperlikesBalanceResponse
		invalid  bool
	}{
		{name: "existing", response: &matchpb.GetSuperlikesBalanceResponse{Balance: 5, Version: 12}},
		{name: "zero", response: &matchpb.GetSuperlikesBalanceResponse{}},
		{name: "nil", invalid: true},
		{name: "negative balance", response: &matchpb.GetSuperlikesBalanceResponse{Balance: -1}, invalid: true},
		{name: "negative version", response: &matchpb.GetSuperlikesBalanceResponse{Version: -1}, invalid: true},
	} {

		t.Run(tc.name, func(t *testing.T) {

			rpc.EXPECT().GetSuperlikesBalance(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, request *matchpb.GetSuperlikesBalanceRequest, _ ...any) (*matchpb.GetSuperlikesBalanceResponse, error) {

				if request.GetUserId() != 42 {
					t.Errorf("unexpected user: %d", request.GetUserId())
				}

				return tc.response, nil
			})
			balance, err := a.GetBalance(context.Background(), 42)

			if tc.invalid {

				if err == nil {
					t.Fatal("invalid response accepted")
				}

			} else if err != nil || balance == nil || balance.Balance != tc.response.GetBalance() || balance.Version != tc.response.GetVersion() {
				t.Fatalf("unexpected balance: %v, %v", balance, err)
			}
		})
	}
}

func TestSuperlikesBalanceAdapterMapsUnavailable(t *testing.T) {

	ctrl := gomock.NewController(t)
	rpc := NewMockMatchServiceClient(ctrl)
	a := client.NewSuperlikesAdapter(rpc)

	for _, code := range []codes.Code{codes.Unavailable, codes.DeadlineExceeded, codes.Internal} {

		original := status.Error(code, "RPC failed")
		rpc.EXPECT().GetSuperlikesBalance(gomock.Any(), gomock.Any()).Return(nil, original)
		_, err := a.GetBalance(context.Background(), 42)

		if !errors.Is(err, original) {
			t.Fatalf("original error lost: %v", err)
		}

		wantUnavailable := code != codes.Internal

		if errors.Is(err, model.ErrSuperlikesUnavailable) != wantUnavailable {
			t.Fatalf("unexpected classification for %s: %v", code, err)
		}
	}
}
