//go:build integration

package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"dating-app/services/matching/internal/model"
	"dating-app/services/matching/internal/repository/postgres"
	"github.com/google/uuid"
)

type swipeTestUser struct{ id, profileID int64 }

func createSwipeTestUser(t *testing.T, db *sql.DB, balance int64) swipeTestUser {

	t.Helper()
	var user swipeTestUser

	if err := db.QueryRow(`INSERT INTO "user" (email,password_hash) VALUES ($1,'test-hash') RETURNING id`, fmt.Sprintf("swipe-%s@example.com", uuid.NewString())).Scan(&user.id); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		db.Exec(`DELETE FROM superlike_operation WHERE swipe_operation_id IN (SELECT id FROM swipe_operation WHERE user_id=$1 OR target_user_id=$1)`, user.id)
		db.Exec(`DELETE FROM swipe_operation WHERE user_id=$1 OR target_user_id=$1`, user.id)
		db.Exec(`DELETE FROM superlike_wallet WHERE user_id=$1`, user.id)
		db.Exec(`DELETE FROM "user" WHERE id=$1`, user.id)
	})

	if err := db.QueryRow(`INSERT INTO profile (user_id) VALUES ($1) RETURNING id`, user.id).Scan(&user.profileID); err != nil {
		t.Fatal(err)
	}

	if _, err := db.Exec(`INSERT INTO superlike_wallet (user_id,balance) VALUES ($1,$2)`, user.id, balance); err != nil {
		t.Fatal(err)
	}

	return user
}

func TestConcurrentSuperlikes(t *testing.T) {

	dsn := os.Getenv("TEST_HISTORY_DATABASE_URL")

	if dsn == "" {
		t.Fatal("TEST_HISTORY_DATABASE_URL is not set; run make test-integration")
	}

	db, err := sql.Open("pgx", dsn)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(8)

	for _, tc := range []struct {
		name                string
		balance             int64
		sameKey, sameTarget bool
		success             int
		wantError           error
	}{
		{name: "same key charged once", balance: 1, sameKey: true, sameTarget: true, success: 2},
		{name: "last unit cannot be overspent", balance: 1, success: 1, wantError: model.ErrInsufficientSuperlikes},
		{name: "same pair with different keys", balance: 2, sameTarget: true, success: 1, wantError: model.ErrMatchAlreadyExists},
	} {

		t.Run(tc.name, func(t *testing.T) {

			author := createSwipeTestUser(t, db, tc.balance)
			targets := []swipeTestUser{createSwipeTestUser(t, db, 0), createSwipeTestUser(t, db, 0)}

			if tc.sameTarget {
				targets[1] = targets[0]
			}

			keys := []string{uuid.NewString(), uuid.NewString()}

			if tc.sameKey {
				keys[1] = keys[0]
			}

			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			start := make(chan struct{})
			type outcome struct {
				result *model.SwipeResult
				err    error
			}
			outcomes := make(chan outcome, 2)
			var wg sync.WaitGroup
			repo := postgres.NewSwipeRepository(db)

			for i := range 2 {
				wg.Add(1)

				go func() {
					defer wg.Done()
					<-start
					result, err := repo.SaveSwipeAndMatch(ctx, &model.Swipe{AuthorID: author.id, TargetID: targets[i].id, Action: model.SwipeSuperLike, IdempotencyKey: keys[i]}, author.profileID, targets[i].profileID)
					outcomes <- outcome{result, err}
				}()
			}

			close(start)
			wg.Wait()
			close(outcomes)
			successes, failures := 0, 0
			var matchID int64

			for got := range outcomes {

				if got.err != nil {
					failures++

					if tc.wantError == nil || !errors.Is(got.err, tc.wantError) {
						t.Fatalf("unexpected concurrent failure: %v", got.err)
					}

					continue
				}

				successes++

				if got.result.Match == nil || !got.result.Match.Created {
					t.Fatalf("missing saved match: %+v", got.result)
				}

				if tc.sameKey && matchID != 0 && matchID != got.result.Match.MatchID {
					t.Fatal("idempotent requests returned different matches")
				}

				matchID = got.result.Match.MatchID
			}

			if successes != tc.success || failures != 2-tc.success {
				t.Fatalf("successes %d, failures %d", successes, failures)
			}

			balance, err := postgres.NewSuperlikesRepository(db).GetBalance(ctx, author.id)

			if err != nil || balance.Balance != tc.balance-1 || balance.Version != 1 {
				t.Fatalf("wallet charged incorrectly: %+v, %v", balance, err)
			}

			for _, table := range []string{"swipe_operation", "superlike_operation"} {
				var count int

				if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+table+" WHERE user_id=$1", author.id).Scan(&count); err != nil || count != 1 {
					t.Fatalf("%s count %d, error %v", table, count, err)
				}
			}
		})
	}
}
