package grpc_test

import (
	"context"
	"errors"
	"testing"

	matchpb "dating-app/services/matching/api/gen/go/match/v1"
	delivery "dating-app/services/matching/internal/delivery/grpc"
	"dating-app/services/matching/internal/model"
	"go.uber.org/mock/gomock"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestHandlePaymentNotification(t *testing.T) {

	for _, tc := range []struct {
		event       string
		protoStatus matchpb.SuperlikesPaymentStatus
		modelStatus model.PaymentStatus
	}{
		{model.PaymentEventSucceeded, matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_SUCCEEDED, model.PaymentStatusSucceeded},
		{model.PaymentEventCanceled, matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_CANCELED, model.PaymentStatusCanceled},
	} {

		t.Run(tc.event, func(t *testing.T) {

			ctrl := gomock.NewController(t)
			svc := NewMockSuperlikesService(ctrl)
			h := delivery.NewMatchHandler(nil, nil, nil, nil, svc)
			svc.EXPECT().HandlePaymentNotification(gomock.Any(), model.PaymentNotification{
				Event: tc.event, ProviderPaymentID: "provider-id", Status: tc.modelStatus,
			}).Return(nil)
			response, err := h.HandlePaymentNotification(context.Background(), &matchpb.HandlePaymentNotificationRequest{
				Event: tc.event, ProviderPaymentId: "provider-id", Status: tc.protoStatus,
			})

			if err != nil || response == nil {
				t.Fatalf("unexpected result: %v, %v", response, err)
			}
		})
	}
}

func TestHandlePaymentNotificationRejectsInvalidRequest(t *testing.T) {

	for _, tc := range []struct {
		name    string
		request *matchpb.HandlePaymentNotificationRequest
	}{
		{name: "nil"},
		{name: "empty", request: &matchpb.HandlePaymentNotificationRequest{}},
		{name: "missing ID", request: &matchpb.HandlePaymentNotificationRequest{Event: model.PaymentEventSucceeded, Status: matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_SUCCEEDED}},
		{name: "blank ID", request: &matchpb.HandlePaymentNotificationRequest{Event: model.PaymentEventSucceeded, ProviderPaymentId: " ", Status: matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_SUCCEEDED}},
		{name: "unknown enum", request: &matchpb.HandlePaymentNotificationRequest{Event: model.PaymentEventSucceeded, ProviderPaymentId: "id", Status: matchpb.SuperlikesPaymentStatus(99)}},
		{name: "pending", request: &matchpb.HandlePaymentNotificationRequest{Event: "payment.pending", ProviderPaymentId: "id", Status: matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_PENDING}},
		{name: "event mismatch", request: &matchpb.HandlePaymentNotificationRequest{Event: model.PaymentEventCanceled, ProviderPaymentId: "id", Status: matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_SUCCEEDED}},
	} {

		t.Run(tc.name, func(t *testing.T) {

			ctrl := gomock.NewController(t)
			svc := NewMockSuperlikesService(ctrl)
			h := delivery.NewMatchHandler(nil, nil, nil, nil, svc)
			response, err := h.HandlePaymentNotification(context.Background(), tc.request)

			if response != nil || status.Code(err) != codes.InvalidArgument {
				t.Fatalf("expected InvalidArgument, got %v, %v", response, err)
			}
		})
	}
}

func TestHandlePaymentNotificationServiceErrors(t *testing.T) {

	for _, tc := range []struct {
		name string
		err  error
		code codes.Code
	}{
		{name: "mismatch", err: model.ErrInvalidPaymentNotification, code: codes.InvalidArgument},
		{name: "provider unavailable", err: model.ErrPaymentProviderUnavailable, code: codes.Unavailable},
		{name: "database failure", err: errors.New("database failure"), code: codes.Internal},
		{name: "canceled", err: context.Canceled, code: codes.Canceled},
	} {

		t.Run(tc.name, func(t *testing.T) {

			ctrl := gomock.NewController(t)
			svc := NewMockSuperlikesService(ctrl)
			h := delivery.NewMatchHandler(nil, nil, nil, nil, svc)
			svc.EXPECT().HandlePaymentNotification(gomock.Any(), gomock.Any()).Return(tc.err)
			response, err := h.HandlePaymentNotification(context.Background(), &matchpb.HandlePaymentNotificationRequest{
				Event: model.PaymentEventSucceeded, ProviderPaymentId: "id", Status: matchpb.SuperlikesPaymentStatus_SUPERLIKES_PAYMENT_STATUS_SUCCEEDED,
			})

			if response != nil || status.Code(err) != tc.code {
				t.Fatalf("expected %s, got %v, %v", tc.code, response, err)
			}

			if tc.err == model.ErrInvalidPaymentNotification {

				found := false

				for _, detail := range status.Convert(err).Details() {

					if info, ok := detail.(*errdetails.ErrorInfo); ok && info.GetDomain() == "matching" && info.GetReason() == "INVALID_PAYMENT_NOTIFICATION" {
						found = true
					}
				}

				if !found {
					t.Fatal("missing domain error details")
				}
			}
		})
	}
}
