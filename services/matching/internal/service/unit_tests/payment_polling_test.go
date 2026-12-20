package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"dating-app/services/matching/internal/model"
	"dating-app/services/matching/internal/service"
	"go.uber.org/mock/gomock"
)

func TestPollPendingPayments(t *testing.T) {

	ctrl := gomock.NewController(t)
	repo := NewMockSuperlikesRepository(ctrl)
	provider := NewMockPaymentProvider(ctrl)
	published := 0
	svc := service.NewSuperlikesService(repo, provider, "https://totally-swipes.ru/feed",
		paymentEventPublisher(func(_ context.Context, event model.Event) error {
			published++

			if event.UserID != 42 {
				t.Errorf("event sent to user %d", event.UserID)
			}

			return nil
		}))

	paid := model.ProviderPayment{ID: "paid", LocalPaymentID: 3, Status: model.PaymentStatusSucceeded, Paid: true}
	canceled := model.ProviderPayment{ID: "canceled", LocalPaymentID: 4, Status: model.PaymentStatusCanceled}

	repo.EXPECT().ClaimPendingPayments(gomock.Any(), 15*time.Second, gomock.Any()).
		Return([]string{"broken", "pending", "unpaid", "paid", "canceled"}, nil)
	provider.EXPECT().GetPayment(gomock.Any(), "broken").Return(nil, model.ErrPaymentProviderUnavailable)
	provider.EXPECT().GetPayment(gomock.Any(), "pending").
		Return(&model.ProviderPayment{ID: "pending", LocalPaymentID: 1, Status: model.PaymentStatusPending}, nil)
	provider.EXPECT().GetPayment(gomock.Any(), "unpaid").
		Return(&model.ProviderPayment{ID: "unpaid", LocalPaymentID: 2, Status: model.PaymentStatusSucceeded}, nil)
	provider.EXPECT().GetPayment(gomock.Any(), "paid").Return(&paid, nil)
	provider.EXPECT().GetPayment(gomock.Any(), "canceled").Return(&canceled, nil)

	// Применяются только конечные статусы, подтверждённые ЮKassa.
	repo.EXPECT().ApplyPaymentNotification(gomock.Any(), paid).
		Return(&model.SuperlikesBalanceChange{UserID: 42, Balance: model.SuperlikesBalance{Balance: 3, Version: 1}}, nil)
	repo.EXPECT().ApplyPaymentNotification(gomock.Any(), canceled).Return(nil, nil)

	if err := svc.PollPendingPayments(context.Background(), 15*time.Second); err != nil {
		t.Fatal(err)
	}

	if published != 1 {
		t.Fatalf("published %d events, want 1", published)
	}
}

func TestPollPendingPaymentsRepositoryFailure(t *testing.T) {

	ctrl := gomock.NewController(t)
	repo := NewMockSuperlikesRepository(ctrl)
	svc := service.NewSuperlikesService(repo, NewMockPaymentProvider(ctrl), "https://totally-swipes.ru/feed", nil)
	want := errors.New("database unavailable")
	repo.EXPECT().ClaimPendingPayments(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, want)

	if err := svc.PollPendingPayments(context.Background(), time.Second); !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

func TestRunPaymentPollingSurvivesErrorsAndStops(t *testing.T) {

	ctrl := gomock.NewController(t)
	repo := NewMockSuperlikesRepository(ctrl)
	svc := service.NewSuperlikesService(repo, NewMockPaymentProvider(ctrl), "https://totally-swipes.ru/feed", nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	first := repo.EXPECT().ClaimPendingPayments(gomock.Any(), gomock.Any(), gomock.Any()).
		Return(nil, errors.New("database unavailable"))
	repo.EXPECT().ClaimPendingPayments(gomock.Any(), gomock.Any(), gomock.Any()).
		DoAndReturn(func(context.Context, time.Duration, int) ([]string, error) {
			cancel()
			return nil, nil
		}).After(first).MinTimes(1)

	done := make(chan struct{})

	go func() {
		defer close(done)
		svc.RunPaymentPolling(ctx, time.Millisecond)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("polling did not stop after cancellation")
	}
}
