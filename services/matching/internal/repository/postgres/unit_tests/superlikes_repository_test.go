package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"dating-app/services/matching/internal/model"
	"dating-app/services/matching/internal/repository/postgres"
	"github.com/DATA-DOG/go-sqlmock"
)

func paymentRows(status model.PaymentStatus, quantity int) *sqlmock.Rows {

	var externalID any
	var link any
	credited := status == model.PaymentStatusSucceeded

	if status != model.PaymentStatusCreating {
		externalID = "remote-id"
	}

	if status == model.PaymentStatusPending {
		link = "https://yookassa.ru/checkout/example"
	}

	return sqlmock.NewRows([]string{
		"id", "status", "quantity", "amount", "currency", "confirmation_url", "credited",
		"balance", "version", "provider_payment_id", "provider_idempotency_key", "return_url", "created_at",
	}).AddRow(501, string(status), quantity, "150.00", "RUB", link, credited, 5, 12,
		externalID, "provider-key", "https://totally-swipes.ru/payments/return", time.Now())
}

func TestCreateSuperlikesPaymentTransaction(t *testing.T) {

	for _, tc := range []struct {
		name     string
		existing bool
		quantity int
		want     error
	}{
		{name: "new", quantity: 3},
		{name: "repeat", existing: true, quantity: 3},
		{name: "different quantity", existing: true, quantity: 4, want: model.ErrIdempotencyConflict},
	} {

		t.Run(tc.name, func(t *testing.T) {

			db, mock, err := sqlmock.New()

			if err != nil {
				t.Fatal(err)
			}

			defer db.Close()
			repo := postgres.NewSuperlikesRepository(db)
			mock.ExpectBegin()
			mock.ExpectExec("INSERT INTO public.superlike_wallet").WithArgs(int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
			insert := mock.ExpectQuery("INSERT INTO public.superlike_payment").WithArgs(int64(42), 3, "150.00", "RUB", "client-key", "provider-key", "https://totally-swipes.ru/payments/return")

			if tc.existing {
				insert.WillReturnError(sql.ErrNoRows)
				mock.ExpectQuery("SELECT id FROM public.superlike_payment").WithArgs(int64(42), "client-key").WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(501))
			} else {
				insert.WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(501))
			}

			mock.ExpectQuery("SELECT p.id, p.status").WithArgs(int64(42), int64(501)).WillReturnRows(paymentRows(model.PaymentStatusCreating, tc.quantity))

			if tc.want != nil {
				mock.ExpectRollback()
			} else {
				mock.ExpectCommit()
			}

			payment, created, err := repo.CreatePayment(context.Background(), model.NewSuperlikesPayment{
				UserID: 42, Quantity: 3, Amount: model.Money{Value: "150.00", Currency: "RUB"},
				IdempotencyKey: "client-key", ProviderIdempotencyKey: "provider-key", ReturnURL: "https://totally-swipes.ru/payments/return",
			})

			if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}

			if err == nil && (payment.Payment.PaymentID != 501 || created == tc.existing) {
				t.Fatalf("unexpected purchase: %v, created %v", payment, created)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSaveProviderPaymentTransaction(t *testing.T) {

	for _, current := range []model.PaymentStatus{model.PaymentStatusCreating, model.PaymentStatusPending, model.PaymentStatusSucceeded, model.PaymentStatusCanceled} {

		t.Run(string(current), func(t *testing.T) {

			db, mock, err := sqlmock.New()

			if err != nil {
				t.Fatal(err)
			}

			defer db.Close()
			repo := postgres.NewSuperlikesRepository(db)
			mock.ExpectBegin()
			mock.ExpectQuery("SELECT p.id, p.status[\\s\\S]*FOR UPDATE OF p").WithArgs(int64(42), int64(501)).WillReturnRows(paymentRows(current, 3))
			link := "https://yookassa.ru/checkout/example"

			if current == model.PaymentStatusCreating {
				mock.ExpectExec("UPDATE public.superlike_payment").WithArgs(int64(42), int64(501), "remote-id", "pending", link).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectQuery("SELECT p.id, p.status").WithArgs(int64(42), int64(501)).WillReturnRows(paymentRows(model.PaymentStatusPending, 3))
			}

			mock.ExpectCommit()
			payment, err := repo.SaveProviderPayment(context.Background(), 42, 501, model.ProviderPayment{
				ID: "remote-id", Status: model.PaymentStatusPending, Amount: model.Money{Value: "150.00", Currency: "RUB"}, ConfirmationURL: &link,
			})

			if err != nil {
				t.Fatal(err)
			}

			if current != model.PaymentStatusCreating && payment.Payment.Status != current {
				t.Fatalf("payment state regressed: %s", payment.Payment.Status)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestGetSuperlikesPaymentNotFound(t *testing.T) {

	db, mock, err := sqlmock.New()

	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT p.id, p.status").WithArgs(int64(42), int64(501)).WillReturnError(sql.ErrNoRows)
	mock.ExpectRollback()
	_, err = postgres.NewSuperlikesRepository(db).GetPayment(context.Background(), 42, 501)

	if !errors.Is(err, model.ErrPaymentNotFound) {
		t.Fatalf("expected payment not found: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestGetSuperlikesBalance(t *testing.T) {

	errFailure := errors.New("database failure")

	for _, tc := range []struct {
		name     string
		queryErr error
		want     model.SuperlikesBalance
	}{
		{name: "existing wallet", want: model.SuperlikesBalance{Balance: 5, Version: 12}},
		{name: "missing wallet", queryErr: sql.ErrNoRows},
		{name: "database failure", queryErr: errFailure},
	} {

		t.Run(tc.name, func(t *testing.T) {

			db, mock, err := sqlmock.New()

			if err != nil {
				t.Fatal(err)
			}

			defer db.Close()
			query := mock.ExpectQuery("SELECT balance, version FROM public.superlike_wallet WHERE user_id = \\$1").WithArgs(int64(42))

			if tc.queryErr != nil {
				query.WillReturnError(tc.queryErr)
			} else {
				query.WillReturnRows(sqlmock.NewRows([]string{"balance", "version"}).AddRow(tc.want.Balance, tc.want.Version))
			}

			balance, err := postgres.NewSuperlikesRepository(db).GetBalance(context.Background(), 42)

			if tc.queryErr == errFailure {

				if !errors.Is(err, errFailure) {
					t.Fatalf("database error lost: %v", err)
				}

			} else if err != nil || balance == nil || *balance != tc.want {
				t.Fatalf("unexpected balance: %v, %v", balance, err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
