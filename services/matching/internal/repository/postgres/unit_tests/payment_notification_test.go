package postgres_test

import (
	"context"
	"errors"
	"testing"

	"dating-app/services/matching/internal/model"
	"dating-app/services/matching/internal/repository/postgres"
	"github.com/DATA-DOG/go-sqlmock"
)

func notificationRows(state model.PaymentStatus, amount, currency string, providerID any) *sqlmock.Rows {

	return sqlmock.NewRows([]string{"user_id", "status", "quantity", "amount", "currency", "provider_payment_id", "credited"}).
		AddRow(42, string(state), 3, amount, currency, providerID, state == model.PaymentStatusSucceeded)
}

func successfulProviderPayment() model.ProviderPayment {

	return model.ProviderPayment{
		ID: "remote-id", LocalPaymentID: 501, Status: model.PaymentStatusSucceeded, Paid: true,
		Amount: model.Money{Value: "150.00", Currency: "RUB"},
	}
}

func TestApplyPaymentNotificationTransaction(t *testing.T) {

	for _, tc := range []struct {
		name       string
		stored     model.PaymentStatus
		remote     model.PaymentStatus
		providerID any
	}{
		{name: "credit pending", stored: model.PaymentStatusPending, remote: model.PaymentStatusSucceeded, providerID: "remote-id"},
		{name: "early webhook", stored: model.PaymentStatusCreating, remote: model.PaymentStatusSucceeded},
		{name: "repeat success", stored: model.PaymentStatusSucceeded, remote: model.PaymentStatusSucceeded, providerID: "remote-id"},
		{name: "cancel pending", stored: model.PaymentStatusPending, remote: model.PaymentStatusCanceled, providerID: "remote-id"},
		{name: "repeat cancellation", stored: model.PaymentStatusCanceled, remote: model.PaymentStatusCanceled, providerID: "remote-id"},
	} {

		t.Run(tc.name, func(t *testing.T) {

			db, mock, err := sqlmock.New()

			if err != nil {
				t.Fatal(err)
			}

			defer db.Close()
			mock.ExpectBegin()
			mock.ExpectQuery("SELECT user_id, status[\\s\\S]*FOR UPDATE").WithArgs(int64(501)).
				WillReturnRows(notificationRows(tc.stored, "150.00", "RUB", tc.providerID))
			repeated := tc.stored == model.PaymentStatusSucceeded || tc.stored == model.PaymentStatusCanceled

			if !repeated {

				if tc.remote == model.PaymentStatusSucceeded {
					mock.ExpectQuery("UPDATE public.superlike_wallet").WithArgs(int64(42), 3).
						WillReturnRows(sqlmock.NewRows([]string{"balance", "version"}).AddRow(8, 13))
					mock.ExpectExec("INSERT INTO public.superlike_operation").WithArgs(int64(42), 3, int64(8), int64(13), int64(501)).
						WillReturnResult(sqlmock.NewResult(1, 1))
				}

				mock.ExpectExec("UPDATE public.superlike_payment").WithArgs(int64(501), "remote-id", string(tc.remote)).
					WillReturnResult(sqlmock.NewResult(0, 1))
			}

			mock.ExpectCommit()
			payment := successfulProviderPayment()
			payment.Status = tc.remote
			payment.Paid = tc.remote == model.PaymentStatusSucceeded

			change, err := postgres.NewSuperlikesRepository(db).ApplyPaymentNotification(context.Background(), payment)

			if err != nil {
				t.Fatal(err)
			}

			if !repeated && tc.remote == model.PaymentStatusSucceeded {

				if change == nil || change.UserID != 42 || change.Balance.Balance != 8 || change.Balance.Version != 13 {
					t.Fatalf("missing committed balance change: %+v", change)
				}

			} else if change != nil {
				t.Fatalf("unexpected balance change: %+v", change)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNotificationRollsBackOnFailure(t *testing.T) {

	for _, failAt := range []string{"wallet", "operation", "payment", "commit"} {

		t.Run(failAt, func(t *testing.T) {

			db, mock, err := sqlmock.New()

			if err != nil {
				t.Fatal(err)
			}

			defer db.Close()
			want := errors.New("database failure")
			mock.ExpectBegin()
			mock.ExpectQuery("SELECT user_id, status[\\s\\S]*FOR UPDATE").WithArgs(int64(501)).
				WillReturnRows(notificationRows(model.PaymentStatusPending, "150.00", "RUB", "remote-id"))
			wallet := mock.ExpectQuery("UPDATE public.superlike_wallet").WithArgs(int64(42), 3)

			if failAt == "wallet" {
				wallet.WillReturnError(want)
			} else {
				wallet.WillReturnRows(sqlmock.NewRows([]string{"balance", "version"}).AddRow(8, 13))
				operation := mock.ExpectExec("INSERT INTO public.superlike_operation").WithArgs(int64(42), 3, int64(8), int64(13), int64(501))

				if failAt == "operation" {
					operation.WillReturnError(want)
				} else {
					operation.WillReturnResult(sqlmock.NewResult(1, 1))
					payment := mock.ExpectExec("UPDATE public.superlike_payment").WithArgs(int64(501), "remote-id", "succeeded")

					if failAt == "payment" {
						payment.WillReturnError(want)
					} else {
						payment.WillReturnResult(sqlmock.NewResult(0, 1))
					}
				}
			}

			if failAt == "commit" {
				mock.ExpectCommit().WillReturnError(want)
			} else {
				mock.ExpectRollback()
			}

			_, err = postgres.NewSuperlikesRepository(db).ApplyPaymentNotification(context.Background(), successfulProviderPayment())

			if !errors.Is(err, want) {
				t.Fatalf("expected database error, got %v", err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNotificationRejectsMismatch(t *testing.T) {

	for _, tc := range []struct {
		name       string
		state      model.PaymentStatus
		amount     string
		currency   string
		providerID string
	}{
		{name: "wrong amount", state: model.PaymentStatusPending, amount: "100.00", currency: "RUB", providerID: "remote-id"},
		{name: "wrong currency", state: model.PaymentStatusPending, amount: "150.00", currency: "USD", providerID: "remote-id"},
		{name: "wrong provider ID", state: model.PaymentStatusPending, amount: "150.00", currency: "RUB", providerID: "other"},
		{name: "conflicting final state", state: model.PaymentStatusCanceled, amount: "150.00", currency: "RUB", providerID: "remote-id"},
	} {

		t.Run(tc.name, func(t *testing.T) {

			db, mock, err := sqlmock.New()

			if err != nil {
				t.Fatal(err)
			}

			defer db.Close()
			mock.ExpectBegin()
			mock.ExpectQuery("SELECT user_id, status[\\s\\S]*FOR UPDATE").WithArgs(int64(501)).
				WillReturnRows(notificationRows(tc.state, tc.amount, tc.currency, tc.providerID))
			mock.ExpectRollback()
			_, err = postgres.NewSuperlikesRepository(db).ApplyPaymentNotification(context.Background(), successfulProviderPayment())

			if !errors.Is(err, model.ErrInvalidPaymentNotification) {
				t.Fatalf("expected invalid notification, got %v", err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
