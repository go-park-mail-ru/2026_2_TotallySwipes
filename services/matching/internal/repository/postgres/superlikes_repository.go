package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"dating-app/services/matching/internal/model"
)

type SuperlikesRepository struct {
	db *sql.DB
}

func NewSuperlikesRepository(db *sql.DB) *SuperlikesRepository {

	return &SuperlikesRepository{db: db}
}

const getSuperlikesBalanceQuery = `
    SELECT balance, version
    FROM public.superlike_wallet
    WHERE user_id = $1`

func (r *SuperlikesRepository) GetBalance(ctx context.Context, userID int64) (*model.SuperlikesBalance, error) {

	var balance model.SuperlikesBalance
	err := r.db.QueryRowContext(ctx, getSuperlikesBalanceQuery, userID).Scan(&balance.Balance, &balance.Version)

	if errors.Is(err, sql.ErrNoRows) {
		return &model.SuperlikesBalance{}, nil
	}

	if err != nil {
		return nil, fmt.Errorf("get superlikes balance: %w", err)
	}

	return &balance, nil
}

const createSuperlikesWalletQuery = `
    INSERT INTO public.superlike_wallet (user_id)
    VALUES ($1)
    ON CONFLICT (user_id) DO NOTHING`

const createSuperlikesPaymentQuery = `
    INSERT INTO public.superlike_payment
        (user_id, quantity, amount, currency, idempotency_key, provider_idempotency_key, return_url)
    VALUES ($1, $2, $3::numeric, $4, $5::uuid, $6::uuid, $7)
    ON CONFLICT (user_id, idempotency_key) DO NOTHING
    RETURNING id`

const findSuperlikesPaymentQuery = `
    SELECT id FROM public.superlike_payment
    WHERE user_id = $1 AND idempotency_key = $2::uuid`

const getSuperlikesPaymentQuery = `
    SELECT p.id, p.status, p.quantity, p.amount::text, p.currency,
           p.confirmation_url, p.credited_at IS NOT NULL,
           w.balance, w.version, p.provider_payment_id,
           p.provider_idempotency_key::text, p.return_url, p.created_at
    FROM public.superlike_payment p
    JOIN public.superlike_wallet w ON w.user_id = p.user_id
    WHERE p.user_id = $1 AND p.id = $2`

const getSuperlikesPaymentForUpdateQuery = `
    SELECT p.id, p.status, p.quantity, p.amount::text, p.currency,
           p.confirmation_url, p.credited_at IS NOT NULL,
           w.balance, w.version, p.provider_payment_id,
           p.provider_idempotency_key::text, p.return_url, p.created_at
    FROM public.superlike_payment p
    JOIN public.superlike_wallet w ON w.user_id = p.user_id
    WHERE p.user_id = $1 AND p.id = $2
    FOR UPDATE OF p`

const saveProviderPaymentQuery = `
    UPDATE public.superlike_payment
    SET provider_payment_id = $3, status = $4, confirmation_url = $5,
        updated_at = clock_timestamp()
    WHERE user_id = $1 AND id = $2 AND status = 'creating'`

const lockPaymentNotificationQuery = `
    SELECT user_id, status, quantity, amount::text, currency,
           provider_payment_id, credited_at IS NOT NULL
    FROM public.superlike_payment
    WHERE id = $1
    FOR UPDATE`

const creditSuperlikesWalletQuery = `
    UPDATE public.superlike_wallet
    SET balance = balance + $2, version = version + 1, updated_at = clock_timestamp()
    WHERE user_id = $1
    RETURNING balance, version`

const insertSuperlikesPurchaseOperationQuery = `
    INSERT INTO public.superlike_operation
        (user_id, kind, delta, balance_after, balance_version, payment_id)
    VALUES ($1, 'purchase', $2, $3, $4, $5)`

const completeSuperlikesPaymentQuery = `
    UPDATE public.superlike_payment
    SET provider_payment_id = $2, status = $3, confirmation_url = NULL,
        credited_at = CASE WHEN $3 = 'succeeded' THEN statement_timestamp() ELSE NULL END,
        updated_at = statement_timestamp()
    WHERE id = $1`

// Выбранным платежам сдвигается updated_at: следующая порция начнётся с других строк,
// а соседняя реплика не проверит те же платежи. Пауза растёт с возрастом платежа.
const claimPendingPaymentsQuery = `
    UPDATE public.superlike_payment
    SET updated_at = clock_timestamp()
    WHERE id IN (
        SELECT id FROM public.superlike_payment
        WHERE status = 'pending'
          AND updated_at <= clock_timestamp()
              - GREATEST(make_interval(secs => $1), (updated_at - created_at) / 10)
        ORDER BY updated_at, id
        LIMIT $2
        FOR UPDATE SKIP LOCKED
    )
    RETURNING provider_payment_id`

// ClaimPendingPayments возвращает внешние ID платежей, которые пора сверить с ЮKassa.
func (r *SuperlikesRepository) ClaimPendingPayments(ctx context.Context, minDelay time.Duration, limit int) ([]string, error) {

	rows, err := r.db.QueryContext(ctx, claimPendingPaymentsQuery, minDelay.Seconds(), limit)

	if err != nil {
		return nil, fmt.Errorf("claim pending payments: query: %w", err)
	}
	defer rows.Close()

	var ids []string

	for rows.Next() {

		var id string

		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("claim pending payments: scan: %w", err)
		}

		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("claim pending payments: rows: %w", err)
	}

	return ids, nil
}

func (r *SuperlikesRepository) ApplyPaymentNotification(ctx context.Context, provider model.ProviderPayment) (*model.SuperlikesBalanceChange, error) {

	if provider.LocalPaymentID <= 0 || provider.ID == "" ||
		(provider.Status != model.PaymentStatusSucceeded && provider.Status != model.PaymentStatusCanceled) ||
		(provider.Status == model.PaymentStatusSucceeded && !provider.Paid) {
		return nil, model.ErrInvalidPaymentNotification
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("apply payment notification: begin: %w", err)
	}
	defer tx.Rollback()

	var userID int64
	var stored model.SuperlikesPaymentResult
	var providerID *string
	err = tx.QueryRowContext(ctx, lockPaymentNotificationQuery, provider.LocalPaymentID).Scan(
		&userID, &stored.Status, &stored.Quantity, &stored.Amount.Value, &stored.Amount.Currency,
		&providerID, &stored.Credited,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrInvalidPaymentNotification
	}

	if err != nil {
		return nil, fmt.Errorf("apply payment notification: lock purchase: %w", err)
	}

	if stored.Amount != provider.Amount || (providerID != nil && *providerID != provider.ID) {
		return nil, model.ErrInvalidPaymentNotification
	}

	switch stored.Status {
	case model.PaymentStatusSucceeded, model.PaymentStatusCanceled:

		if stored.Status != provider.Status || stored.Credited != (stored.Status == model.PaymentStatusSucceeded) {
			return nil, model.ErrInvalidPaymentNotification
		}

		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf("apply payment notification: commit repeat: %w", err)
		}

		return nil, nil
	case model.PaymentStatusCreating, model.PaymentStatusPending:
	default:
		return nil, model.ErrInvalidPaymentNotification
	}

	var change *model.SuperlikesBalanceChange

	if provider.Status == model.PaymentStatusSucceeded {

		var balance model.SuperlikesBalance
		err := tx.QueryRowContext(ctx, creditSuperlikesWalletQuery, userID, stored.Quantity).Scan(&balance.Balance, &balance.Version)

		if err != nil {
			return nil, fmt.Errorf("apply payment notification: credit wallet: %w", err)
		}

		if _, err := tx.ExecContext(ctx, insertSuperlikesPurchaseOperationQuery,
			userID, stored.Quantity, balance.Balance, balance.Version, provider.LocalPaymentID); err != nil {
			return nil, fmt.Errorf("apply payment notification: insert operation: %w", err)
		}

		change = &model.SuperlikesBalanceChange{UserID: userID, Balance: balance}
	}

	if _, err := tx.ExecContext(ctx, completeSuperlikesPaymentQuery, provider.LocalPaymentID, provider.ID, string(provider.Status)); err != nil {
		return nil, fmt.Errorf("apply payment notification: complete purchase: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("apply payment notification: commit: %w", err)
	}

	return change, nil
}

func (r *SuperlikesRepository) CreatePayment(ctx context.Context, input model.NewSuperlikesPayment) (*model.StoredSuperlikesPayment, bool, error) {

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, fmt.Errorf("create payment: begin: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, createSuperlikesWalletQuery, input.UserID); err != nil {
		return nil, false, fmt.Errorf("create payment: wallet: %w", err)
	}

	var paymentID int64
	err = tx.QueryRowContext(ctx, createSuperlikesPaymentQuery,
		input.UserID, input.Quantity, input.Amount.Value, input.Amount.Currency,
		input.IdempotencyKey, input.ProviderIdempotencyKey, input.ReturnURL).Scan(&paymentID)
	created := err == nil

	if errors.Is(err, sql.ErrNoRows) {
		err = tx.QueryRowContext(ctx, findSuperlikesPaymentQuery, input.UserID, input.IdempotencyKey).Scan(&paymentID)
	}

	if err != nil {
		return nil, false, fmt.Errorf("create payment: insert or find: %w", err)
	}

	payment, err := getSuperlikesPayment(ctx, tx, getSuperlikesPaymentQuery, input.UserID, paymentID)
	if err != nil {
		return nil, false, err
	}

	if payment.Payment.Quantity != input.Quantity {
		return nil, false, model.ErrIdempotencyConflict
	}

	if err := tx.Commit(); err != nil {
		return nil, false, fmt.Errorf("create payment: commit: %w", err)
	}

	return payment, created, nil
}

func (r *SuperlikesRepository) GetPayment(ctx context.Context, userID, paymentID int64) (*model.StoredSuperlikesPayment, error) {

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("get payment: begin: %w", err)
	}
	defer tx.Rollback()

	payment, err := getSuperlikesPayment(ctx, tx, getSuperlikesPaymentQuery, userID, paymentID)

	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("get payment: commit: %w", err)
	}

	return payment, nil
}

func (r *SuperlikesRepository) SaveProviderPayment(ctx context.Context, userID, paymentID int64, provider model.ProviderPayment) (*model.StoredSuperlikesPayment, error) {

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("save provider payment: begin: %w", err)
	}
	defer tx.Rollback()

	payment, err := getSuperlikesPayment(ctx, tx, getSuperlikesPaymentForUpdateQuery, userID, paymentID)

	if err != nil {
		return nil, err
	}

	if provider.ID == "" || provider.Amount != payment.Payment.Amount ||
		(payment.ProviderPaymentID != nil && *payment.ProviderPaymentID != provider.ID) {
		return nil, model.ErrInvalidPaymentProviderResponse
	}

	if payment.Payment.Status == model.PaymentStatusCreating {

		if provider.Status != model.PaymentStatusPending && provider.Status != model.PaymentStatusCanceled {
			return nil, model.ErrInvalidPaymentProviderResponse
		}

		if _, err := tx.ExecContext(ctx, saveProviderPaymentQuery, userID, paymentID, provider.ID, string(provider.Status), provider.ConfirmationURL); err != nil {
			return nil, fmt.Errorf("save provider payment: update: %w", err)
		}

		payment, err = getSuperlikesPayment(ctx, tx, getSuperlikesPaymentQuery, userID, paymentID)

		if err != nil {
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("save provider payment: commit: %w", err)
	}

	return payment, nil
}

func getSuperlikesPayment(ctx context.Context, tx *sql.Tx, query string, userID, paymentID int64) (*model.StoredSuperlikesPayment, error) {

	var payment model.StoredSuperlikesPayment
	err := tx.QueryRowContext(ctx, query, userID, paymentID).Scan(
		&payment.Payment.PaymentID, &payment.Payment.Status, &payment.Payment.Quantity,
		&payment.Payment.Amount.Value, &payment.Payment.Amount.Currency, &payment.Payment.ConfirmationURL,
		&payment.Payment.Credited, &payment.Payment.Balance.Balance, &payment.Payment.Balance.Version,
		&payment.ProviderPaymentID, &payment.ProviderIdempotencyKey, &payment.ReturnURL, &payment.CreatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.ErrPaymentNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get payment: query: %w", err)
	}

	return &payment, nil
}
