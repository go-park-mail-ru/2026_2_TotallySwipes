//go:build integration

package postgres_test

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"reflect"
	"sort"
	"testing"
	"time"

	"dating-app/services/matching/internal/model"
	"dating-app/services/matching/internal/repository/postgres"
	"github.com/google/uuid"
)

func TestClaimPendingPayments(t *testing.T) {

	dsn := os.Getenv("TEST_HISTORY_DATABASE_URL")

	if dsn == "" {
		t.Fatal("TEST_HISTORY_DATABASE_URL is not set; run make test-integration")
	}

	db, err := sql.Open("pgx", dsn)

	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()
	var userID int64

	if err := db.QueryRow(`INSERT INTO "user" (email,password_hash) VALUES ($1,'test-hash') RETURNING id`,
		fmt.Sprintf("poll-%s@example.com", uuid.NewString())).Scan(&userID); err != nil {
		t.Fatal(err)
	}

	defer func() {
		db.Exec(`DELETE FROM superlike_operation WHERE user_id=$1`, userID)
		db.Exec(`DELETE FROM superlike_payment WHERE user_id=$1`, userID)
		db.Exec(`DELETE FROM superlike_wallet WHERE user_id=$1`, userID)
		db.Exec(`DELETE FROM "user" WHERE id=$1`, userID)
	}()

	if _, err := db.Exec(`INSERT INTO superlike_wallet (user_id) VALUES ($1)`, userID); err != nil {
		t.Fatal(err)
	}

	prefix := uuid.NewString()
	localIDs := map[string]int64{}

	// created и updated — сколько назад создан и последний раз проверен платёж.
	add := func(name, status string, created, updated time.Duration) {

		t.Helper()
		var id int64
		var providerID any = prefix + name

		if status == "creating" {
			providerID = nil
		}

		if err := db.QueryRow(`
			INSERT INTO superlike_payment (user_id, provider_payment_id, idempotency_key, provider_idempotency_key,
				quantity, amount, status, return_url, created_at, updated_at)
			VALUES ($1, $2, $3, $4, 3, 150, $5, 'https://totally-swipes.ru/feed',
				now() - make_interval(secs => $6), now() - make_interval(secs => $7)) RETURNING id`,
			userID, providerID, uuid.NewString(), uuid.NewString(), status, created.Seconds(), updated.Seconds()).Scan(&id); err != nil {
			t.Fatal(err)
		}

		localIDs[name] = id
	}

	add("due", "pending", time.Minute, time.Minute)
	add("fresh", "pending", 5*time.Second, 5*time.Second)
	add("old-recent", "pending", 10*time.Hour, time.Minute)
	add("old-due", "pending", 10*time.Hour, 2*time.Hour)
	add("canceled", "canceled", time.Hour, time.Hour)
	add("creating", "creating", time.Hour, time.Hour)

	repo := postgres.NewSuperlikesRepository(db)

	// Строку, занятую другой транзакцией, опрос пропускает без ожидания.
	tx, err := db.Begin()

	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`SELECT 1 FROM superlike_payment WHERE id=$1 FOR UPDATE`, localIDs["old-due"]); err != nil {
		t.Fatal(err)
	}

	claim := func(want ...string) {

		t.Helper()
		claimCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		got, err := repo.ClaimPendingPayments(claimCtx, 15*time.Second, 20)

		if err != nil {
			t.Fatal(err)
		}

		var expected []string

		for _, name := range want {
			expected = append(expected, prefix+name)
		}

		sort.Strings(got)
		sort.Strings(expected)

		if !reflect.DeepEqual(got, expected) {
			t.Fatalf("claimed %v, want %v", got, expected)
		}
	}

	claim("due")

	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}

	claim("old-due")
	claim()

	// Опрос и webhook могут завершить один платёж: начисление остаётся единственным.
	payment := model.ProviderPayment{
		ID: prefix + "due", LocalPaymentID: localIDs["due"], Status: model.PaymentStatusSucceeded, Paid: true,
		Amount: model.Money{Value: "150.00", Currency: "RUB"},
	}

	for attempt, credited := range []bool{true, false} {

		change, err := repo.ApplyPaymentNotification(ctx, payment)

		if err != nil || (change != nil) != credited {
			t.Fatalf("attempt %d: change %v, error %v", attempt, change, err)
		}
	}

	balance, err := repo.GetBalance(ctx, userID)

	if err != nil || balance.Balance != 3 {
		t.Fatalf("balance %v, error %v", balance, err)
	}
}
