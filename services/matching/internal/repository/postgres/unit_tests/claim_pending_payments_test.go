package postgres_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"dating-app/services/matching/internal/repository/postgres"
	"github.com/DATA-DOG/go-sqlmock"
)

func TestClaimPendingPayments(t *testing.T) {

	db, mock, err := sqlmock.New()

	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := postgres.NewSuperlikesRepository(db)
	mock.ExpectQuery("UPDATE public.superlike_payment").WithArgs(15.0, 20).
		WillReturnRows(sqlmock.NewRows([]string{"provider_payment_id"}).AddRow("first").AddRow("second"))

	ids, err := repo.ClaimPendingPayments(context.Background(), 15*time.Second, 20)

	if err != nil || !reflect.DeepEqual(ids, []string{"first", "second"}) {
		t.Fatalf("got %v, %v", ids, err)
	}

	want := errors.New("database unavailable")
	mock.ExpectQuery("UPDATE public.superlike_payment").WillReturnError(want)

	if _, err := repo.ClaimPendingPayments(context.Background(), time.Second, 20); !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
