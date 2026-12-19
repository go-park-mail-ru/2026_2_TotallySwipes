package service_test

import (
	"context"
	"errors"
	"testing"

	"dating-app/services/matching/internal/model"
	"dating-app/services/matching/internal/service"
	"go.uber.org/mock/gomock"
)

func TestHandlePaymentNotificationService(t *testing.T) {

	for _, state := range []struct {
		event  string
		status model.PaymentStatus
		paid   bool
	}{
		{model.PaymentEventSucceeded, model.PaymentStatusSucceeded, true},
		{model.PaymentEventCanceled, model.PaymentStatusCanceled, false},
	} {

		t.Run(state.event, func(t *testing.T) {

			ctrl := gomock.NewController(t)
			repo := NewMockSuperlikesRepository(ctrl)
			provider := NewMockPaymentProvider(ctrl)
			svc := service.NewSuperlikesService(repo, provider, "https://totally-swipes.ru/feed")
			payment := model.ProviderPayment{
				ID: "remote-id", LocalPaymentID: 501, Status: state.status, Paid: state.paid,
				Amount: model.Money{Value: "150.00", Currency: "RUB"}, Test: true,
			}
			check := provider.EXPECT().GetPayment(gomock.Any(), "remote-id").Return(&payment, nil)
			repo.EXPECT().ApplyPaymentNotification(gomock.Any(), payment).Return(nil).After(check)
			err := svc.HandlePaymentNotification(context.Background(), model.PaymentNotification{
				Event: state.event, ProviderPaymentID: "remote-id", Status: state.status,
			})

			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNotificationDoesNotTrustIncomingStatus(t *testing.T) {

	for _, tc := range []struct {
		name        string
		payment     *model.ProviderPayment
		providerErr error
		want        error
	}{
		{name: "actual canceled", payment: &model.ProviderPayment{ID: "remote-id", LocalPaymentID: 501, Status: model.PaymentStatusCanceled}, want: model.ErrInvalidPaymentNotification},
		{name: "not paid", payment: &model.ProviderPayment{ID: "remote-id", LocalPaymentID: 501, Status: model.PaymentStatusSucceeded}, want: model.ErrInvalidPaymentNotification},
		{name: "wrong ID", payment: &model.ProviderPayment{ID: "other", LocalPaymentID: 501, Status: model.PaymentStatusSucceeded, Paid: true}, want: model.ErrInvalidPaymentNotification},
		{name: "unknown purchase", payment: &model.ProviderPayment{ID: "remote-id", Status: model.PaymentStatusSucceeded, Paid: true}, want: model.ErrInvalidPaymentNotification},
		{name: "provider unavailable", providerErr: model.ErrPaymentProviderUnavailable, want: model.ErrPaymentProviderUnavailable},
	} {

		t.Run(tc.name, func(t *testing.T) {

			ctrl := gomock.NewController(t)
			repo := NewMockSuperlikesRepository(ctrl)
			provider := NewMockPaymentProvider(ctrl)
			svc := service.NewSuperlikesService(repo, provider, "https://totally-swipes.ru/feed")
			provider.EXPECT().GetPayment(gomock.Any(), "remote-id").Return(tc.payment, tc.providerErr)
			err := svc.HandlePaymentNotification(context.Background(), model.PaymentNotification{
				Event: model.PaymentEventSucceeded, ProviderPaymentID: "remote-id", Status: model.PaymentStatusSucceeded,
			})

			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestNotificationPersistenceFailure(t *testing.T) {

	ctrl := gomock.NewController(t)
	repo := NewMockSuperlikesRepository(ctrl)
	provider := NewMockPaymentProvider(ctrl)
	svc := service.NewSuperlikesService(repo, provider, "https://totally-swipes.ru/feed")
	payment := model.ProviderPayment{ID: "remote-id", LocalPaymentID: 501, Status: model.PaymentStatusSucceeded, Paid: true}
	want := errors.New("commit failed")
	provider.EXPECT().GetPayment(gomock.Any(), "remote-id").Return(&payment, nil)
	repo.EXPECT().ApplyPaymentNotification(gomock.Any(), payment).Return(want)
	err := svc.HandlePaymentNotification(context.Background(), model.PaymentNotification{
		Event: model.PaymentEventSucceeded, ProviderPaymentID: "remote-id", Status: model.PaymentStatusSucceeded,
	})

	if !errors.Is(err, want) {
		t.Fatalf("persistence error lost: %v", err)
	}
}
