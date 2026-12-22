package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"dating-app/services/matching/internal/model"
	"dating-app/services/matching/internal/service"
	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
)

func storedPayment() *model.StoredSuperlikesPayment {

	return &model.StoredSuperlikesPayment{
		Payment: model.SuperlikesPaymentResult{
			PaymentID: 501, Quantity: 3, Status: model.PaymentStatusCreating,
			Amount: model.Money{Value: "150.00", Currency: "RUB"},
		},
		ProviderIdempotencyKey: "provider-key",
		ReturnURL:              "https://totally-swipes.ru/payments/return",
		CreatedAt:              time.Now(),
	}
}

func TestSuperlikesGetBalance(t *testing.T) {

	ctrl := gomock.NewController(t)
	repo := NewMockSuperlikesRepository(ctrl)
	svc := service.NewSuperlikesService(repo, nil, "", nil)
	want := &model.SuperlikesBalance{Balance: 5, Version: 12}
	repo.EXPECT().GetBalance(gomock.Any(), int64(42)).Return(want, nil)
	balance, err := svc.GetBalance(context.Background(), 42)

	if err != nil || balance == nil || *balance != *want {
		t.Fatalf("unexpected balance: %v, %v", balance, err)
	}

	for _, userID := range []int64{0, -1} {

		if _, err := svc.GetBalance(context.Background(), userID); !errors.Is(err, model.ErrInvalidPaymentRequest) {
			t.Fatalf("invalid user accepted: %d, %v", userID, err)
		}
	}

	errFailure := errors.New("database failure")
	repo.EXPECT().GetBalance(gomock.Any(), int64(42)).Return(nil, errFailure)

	if _, err := svc.GetBalance(context.Background(), 42); !errors.Is(err, errFailure) {
		t.Fatalf("database error lost: %v", err)
	}
}

func TestSuperlikesCreatePayment(t *testing.T) {

	for _, tc := range []struct {
		name        string
		created     bool
		providerErr error
	}{
		{name: "new", created: true},
		{name: "retry creating"},
		{name: "unknown result", created: true, providerErr: model.ErrPaymentProviderUnavailable},
	} {

		t.Run(tc.name, func(t *testing.T) {

			ctrl := gomock.NewController(t)
			repo := NewMockSuperlikesRepository(ctrl)
			provider := NewMockPaymentProvider(ctrl)
			svc := service.NewSuperlikesService(repo, provider, "https://totally-swipes.ru/payments/return", nil)
			key := uuid.NewString()
			stored := storedPayment()
			input := model.CreateSuperlikesPaymentInput{Quantity: 3, IdempotencyKey: key}
			create := repo.EXPECT().CreatePayment(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, in model.NewSuperlikesPayment) (*model.StoredSuperlikesPayment, bool, error) {

				if in.UserID != 42 || in.Quantity != 3 || in.Amount.Value != "150.00" || in.IdempotencyKey != key {
					t.Errorf("unexpected purchase: %+v", in)
				}

				if _, err := uuid.Parse(in.ProviderIdempotencyKey); err != nil {
					t.Error("missing provider key")
				}

				return stored, tc.created, nil
			})
			remote := &model.ProviderPayment{ID: "remote-id", Status: model.PaymentStatusPending, Amount: stored.Payment.Amount}
			call := provider.EXPECT().CreatePayment(gomock.Any(), model.ProviderPaymentInput{
				PaymentID: 501, Amount: stored.Payment.Amount, IdempotencyKey: "provider-key",
				ReturnURL: "https://totally-swipes.ru/payments/return?payment_id=501", Description: "Покупка 3 суперлайков",
			}).Return(remote, tc.providerErr).After(create)

			if tc.providerErr == nil {
				pending := *stored
				pending.Payment.Status = model.PaymentStatusPending
				repo.EXPECT().SaveProviderPayment(gomock.Any(), int64(42), int64(501), *remote).Return(&pending, nil).After(call)
			}

			result, created, err := svc.CreatePayment(context.Background(), 42, input)

			if err != nil || created != tc.created || result.PaymentID != 501 {
				t.Fatalf("unexpected result: %v, %v, %v", result, created, err)
			}

			want := model.PaymentStatusPending

			if tc.providerErr != nil {
				want = model.PaymentStatusCreating
			}

			if result.Status != want || result.Credited {
				t.Fatalf("unexpected state: %+v", result)
			}
		})
	}
}

func TestSuperlikesCreatePaymentExisting(t *testing.T) {

	ctrl := gomock.NewController(t)
	repo := NewMockSuperlikesRepository(ctrl)
	provider := NewMockPaymentProvider(ctrl)
	svc := service.NewSuperlikesService(repo, provider, "https://totally-swipes.ru/payments/return", nil)
	stored := storedPayment()
	stored.Payment.Status = model.PaymentStatusPending
	repo.EXPECT().CreatePayment(gomock.Any(), gomock.Any()).Return(stored, false, nil)
	result, created, err := svc.CreatePayment(context.Background(), 42, model.CreateSuperlikesPaymentInput{Quantity: 3, IdempotencyKey: uuid.NewString()})

	if err != nil || created || result.Status != model.PaymentStatusPending {
		t.Fatalf("unexpected existing result: %v, %v", result, err)
	}
}

func TestSuperlikesPaymentConflictAndValidation(t *testing.T) {

	ctrl := gomock.NewController(t)
	repo := NewMockSuperlikesRepository(ctrl)
	provider := NewMockPaymentProvider(ctrl)
	svc := service.NewSuperlikesService(repo, provider, "https://totally-swipes.ru/payments/return", nil)
	repo.EXPECT().CreatePayment(gomock.Any(), gomock.Any()).Return(nil, false, model.ErrIdempotencyConflict)
	_, _, err := svc.CreatePayment(context.Background(), 42, model.CreateSuperlikesPaymentInput{Quantity: 3, IdempotencyKey: uuid.NewString()})

	if !errors.Is(err, model.ErrIdempotencyConflict) {
		t.Fatalf("conflict lost: %v", err)
	}

	_, _, err = svc.CreatePayment(context.Background(), 42, model.CreateSuperlikesPaymentInput{Quantity: 3, IdempotencyKey: "invalid"})

	if !errors.Is(err, model.ErrInvalidPaymentRequest) {
		t.Fatalf("invalid key accepted: %v", err)
	}

	_, _, err = svc.CreatePayment(context.Background(), 42, model.CreateSuperlikesPaymentInput{Quantity: 101, IdempotencyKey: uuid.NewString()})

	if !errors.Is(err, model.ErrInvalidAmountSuperlikes) {
		t.Fatalf("invalid quantity accepted: %v", err)
	}
}

func TestSuperlikesDoesNotRetryExpiredProviderKey(t *testing.T) {

	ctrl := gomock.NewController(t)
	repo := NewMockSuperlikesRepository(ctrl)
	provider := NewMockPaymentProvider(ctrl)
	svc := service.NewSuperlikesService(repo, provider, "https://totally-swipes.ru/payments/return", nil)
	stored := storedPayment()
	stored.CreatedAt = time.Now().Add(-25 * time.Hour)
	repo.EXPECT().CreatePayment(gomock.Any(), gomock.Any()).Return(stored, false, nil)
	_, _, err := svc.CreatePayment(context.Background(), 42, model.CreateSuperlikesPaymentInput{Quantity: 3, IdempotencyKey: uuid.NewString()})

	if !errors.Is(err, model.ErrPaymentProviderUnavailable) {
		t.Fatalf("expected reconciliation requirement, got %v", err)
	}
}

func TestSuperlikesCreateDoesNotCreditBalance(t *testing.T) {

	for _, remoteStatus := range []model.PaymentStatus{model.PaymentStatusSucceeded, model.PaymentStatusCanceled} {

		t.Run(string(remoteStatus), func(t *testing.T) {

			ctrl := gomock.NewController(t)
			repo := NewMockSuperlikesRepository(ctrl)
			provider := NewMockPaymentProvider(ctrl)
			svc := service.NewSuperlikesService(repo, provider, "https://totally-swipes.ru/payments/return", nil)
			stored := storedPayment()
			repo.EXPECT().CreatePayment(gomock.Any(), gomock.Any()).Return(stored, true, nil)
			provider.EXPECT().CreatePayment(gomock.Any(), gomock.Any()).Return(&model.ProviderPayment{
				ID: "remote-id", Status: remoteStatus, Amount: stored.Payment.Amount,
			}, nil)
			repo.EXPECT().SaveProviderPayment(gomock.Any(), int64(42), int64(501), gomock.Any()).DoAndReturn(func(_ context.Context, _, _ int64, payment model.ProviderPayment) (*model.StoredSuperlikesPayment, error) {

				want := model.PaymentStatusPending

				if remoteStatus == model.PaymentStatusCanceled {
					want = model.PaymentStatusCanceled
				}

				if payment.Status != want || payment.ConfirmationURL != nil {
					t.Errorf("unexpected state before confirmation: %+v", payment)
				}

				stored.Payment.Status = payment.Status
				return stored, nil
			})
			payment, _, err := svc.CreatePayment(context.Background(), 42, model.CreateSuperlikesPaymentInput{Quantity: 3, IdempotencyKey: uuid.NewString()})

			if err != nil || payment.Credited || payment.Balance.Balance != 0 {
				t.Fatalf("creation must not credit balance: %+v, %v", payment, err)
			}
		})
	}
}
