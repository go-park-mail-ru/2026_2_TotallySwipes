package service

import (
	"context"
	"log/slog"
	"time"

	"dating-app/services/matching/internal/model"
)

const pendingPaymentsBatch = 20

// RunPaymentPolling завершает покупки, по которым не пришло уведомление ЮKassa.
// Блокируется до отмены контекста.
func (s *SuperlikesService) RunPaymentPolling(ctx context.Context, interval time.Duration) {

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {

		if err := s.PollPendingPayments(ctx, interval); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "poll pending payments", "error", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// PollPendingPayments сверяет с ЮKassa одну порцию незавершённых платежей.
// Ошибка одного платежа не мешает проверить остальные.
func (s *SuperlikesService) PollPendingPayments(ctx context.Context, minDelay time.Duration) error {

	ids, err := s.repo.ClaimPendingPayments(ctx, minDelay, pendingPaymentsBatch)

	if err != nil {
		return err
	}

	for _, id := range ids {

		if ctx.Err() != nil {
			return ctx.Err()
		}

		if err := s.pollPayment(ctx, id); err != nil && ctx.Err() == nil {
			slog.WarnContext(ctx, "poll payment", "provider_payment_id", id, "error", err)
		}
	}

	return nil
}

func (s *SuperlikesService) pollPayment(ctx context.Context, providerPaymentID string) error {

	payment, err := s.fetchPayment(ctx, providerPaymentID)

	if err != nil {
		return err
	}

	if payment.Status == model.PaymentStatusPending {
		return nil
	}

	if err := s.applyPayment(ctx, *payment); err != nil {
		return err
	}

	slog.InfoContext(ctx, "polled payment finished", "payment_id", payment.LocalPaymentID, "status", payment.Status)

	return nil
}
