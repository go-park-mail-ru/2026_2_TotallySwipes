package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"time"

	"dating-app/services/matching/internal/model"

	"github.com/google/uuid"
)

const (
	superlikePriceRubles   int64  = 50
	maxSuperlikesQuantity  int    = 100
	defaultCurrency        string = "RUB"
	providerIdempotencyTTL        = 24 * time.Hour
)

type PaymentProvider interface {
	CreatePayment(ctx context.Context, input model.ProviderPaymentInput) (*model.ProviderPayment, error)
	GetPayment(ctx context.Context, providerPaymentID string) (*model.ProviderPayment, error)
}

type SuperlikesService struct {
	payments  PaymentProvider
	repo      SuperlikesRepository
	returnURL string
	publisher EventPublisher
}

type SuperlikesRepository interface {
	GetBalance(ctx context.Context, userID int64) (*model.SuperlikesBalance, error)
	CreatePayment(ctx context.Context, input model.NewSuperlikesPayment) (*model.StoredSuperlikesPayment, bool, error)
	GetPayment(ctx context.Context, userID, paymentID int64) (*model.StoredSuperlikesPayment, error)
	SaveProviderPayment(ctx context.Context, userID, paymentID int64, payment model.ProviderPayment) (*model.StoredSuperlikesPayment, error)
	ApplyPaymentNotification(ctx context.Context, payment model.ProviderPayment) (*model.SuperlikesBalanceChange, error)
	ClaimPendingPayments(ctx context.Context, minDelay time.Duration, limit int) ([]string, error)
}

func NewSuperlikesService(repo SuperlikesRepository, payments PaymentProvider, returnURL string, publisher EventPublisher) *SuperlikesService {

	return &SuperlikesService{repo: repo, payments: payments, returnURL: returnURL, publisher: publisher}
}

func (s *SuperlikesService) GetBalance(ctx context.Context, userID int64) (*model.SuperlikesBalance, error) {

	if userID <= 0 {
		return nil, model.ErrInvalidPaymentRequest
	}

	return s.repo.GetBalance(ctx, userID)
}

func (s *SuperlikesService) HandlePaymentNotification(ctx context.Context, notification model.PaymentNotification) error {

	if err := notification.Validate(); err != nil {
		return err
	}

	payment, err := s.fetchPayment(ctx, notification.ProviderPaymentID)

	if err != nil {
		return err
	}

	if payment.Status != notification.Status {
		return model.ErrInvalidPaymentNotification
	}

	return s.applyPayment(ctx, *payment)
}

// fetchPayment получает платёж из ЮKassa и проверяет его ID, номер покупки и признак оплаты.
func (s *SuperlikesService) fetchPayment(ctx context.Context, providerPaymentID string) (*model.ProviderPayment, error) {

	payment, err := s.payments.GetPayment(ctx, providerPaymentID)

	if err != nil {
		return nil, err
	}

	if payment == nil {
		return nil, model.ErrInvalidPaymentProviderResponse
	}

	if payment.ID != providerPaymentID || payment.LocalPaymentID <= 0 ||
		payment.Status == model.PaymentStatusSucceeded && !payment.Paid {
		return nil, model.ErrInvalidPaymentNotification
	}

	return payment, nil
}

// applyPayment сохраняет конечный статус; повторный вызов баланс не меняет.
func (s *SuperlikesService) applyPayment(ctx context.Context, payment model.ProviderPayment) error {

	change, err := s.repo.ApplyPaymentNotification(ctx, payment)

	if err != nil {
		return err
	}

	if change != nil {
		publishSuperlikesUpdated(ctx, s.publisher, change.UserID, change.Balance)
	}

	return nil
}

func (s *SuperlikesService) CreatePayment(ctx context.Context, userID int64, input model.CreateSuperlikesPaymentInput) (*model.SuperlikesPaymentResult, bool, error) {

	key, err := uuid.Parse(input.IdempotencyKey)

	if userID <= 0 || err != nil || !strings.EqualFold(input.IdempotencyKey, key.String()) {
		return nil, false, model.ErrInvalidPaymentRequest
	}

	price, err := s.CalculatePrice(ctx, input.Quantity)

	if err != nil {
		return nil, false, err
	}

	stored, created, err := s.repo.CreatePayment(ctx, model.NewSuperlikesPayment{
		UserID:                 userID,
		Quantity:               input.Quantity,
		Amount:                 price.Amount,
		IdempotencyKey:         key.String(),
		ProviderIdempotencyKey: uuid.NewString(),
		ReturnURL:              s.returnURL,
	})

	if err != nil {
		return nil, false, err
	}

	if stored.Payment.Status != model.PaymentStatusCreating || stored.ProviderPaymentID != nil {
		return &stored.Payment, created, nil
	}

	if time.Since(stored.CreatedAt) >= providerIdempotencyTTL {
		return nil, false, model.ErrPaymentProviderUnavailable
	}

	returnURL, err := url.Parse(stored.ReturnURL)

	if err != nil || returnURL.Host == "" || returnURL.Scheme != "https" || returnURL.User != nil {
		return nil, false, fmt.Errorf("invalid payment return URL")
	}

	query := returnURL.Query()
	query.Set("payment_id", strconv.FormatInt(stored.Payment.PaymentID, 10))
	returnURL.RawQuery = query.Encode()

	payment, err := s.payments.CreatePayment(ctx, model.ProviderPaymentInput{
		PaymentID:      stored.Payment.PaymentID,
		Amount:         stored.Payment.Amount,
		IdempotencyKey: stored.ProviderIdempotencyKey,
		ReturnURL:      returnURL.String(),
		Description:    fmt.Sprintf("Покупка %d суперлайков", stored.Payment.Quantity),
	})

	if err != nil {
		if errors.Is(err, model.ErrPaymentProviderUnavailable) || errors.Is(err, model.ErrInvalidPaymentProviderResponse) {
			slog.WarnContext(ctx, "payment creation result unknown", "payment_id", stored.Payment.PaymentID, "error", err)
			return &stored.Payment, created, nil
		}

		return nil, false, err
	}

	if payment == nil {
		return nil, false, model.ErrInvalidPaymentProviderResponse
	}

	switch payment.Status {
	case model.PaymentStatusSucceeded:
		payment.Status = model.PaymentStatusPending
		payment.ConfirmationURL = nil
	case model.PaymentStatusCanceled:
		payment.ConfirmationURL = nil
	case model.PaymentStatusPending:
	default:
		return nil, false, model.ErrInvalidPaymentProviderResponse
	}

	stored, err = s.repo.SaveProviderPayment(ctx, userID, stored.Payment.PaymentID, *payment)

	if err != nil {
		return nil, false, err
	}

	return &stored.Payment, created, nil
}

func (s *SuperlikesService) GetPayment(ctx context.Context, userID, paymentID int64) (*model.SuperlikesPaymentResult, error) {

	if userID <= 0 || paymentID <= 0 {
		return nil, model.ErrInvalidPaymentRequest
	}

	payment, err := s.repo.GetPayment(ctx, userID, paymentID)

	if err != nil {
		return nil, err
	}

	return &payment.Payment, nil
}

func (s *SuperlikesService) CalculatePrice(ctx context.Context, quantity int) (*model.SuperlikesPrice, error) {

	if quantity < 1 || quantity > maxSuperlikesQuantity {
		return nil, model.ErrInvalidAmountSuperlikes
	}

	total := int64(quantity) * superlikePriceRubles

	return &model.SuperlikesPrice{
		Quantity:  quantity,
		UnitPrice: fmt.Sprintf("%d.00", superlikePriceRubles),
		Amount: model.Money{
			Value:    fmt.Sprintf("%d.00", total),
			Currency: defaultCurrency,
		},
	}, nil
}
