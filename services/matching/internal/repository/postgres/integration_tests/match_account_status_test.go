//go:build integration

package postgres_test

import (
	"context"
	"database/sql"
	"dating-app/services/matching/internal/model"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"dating-app/services/matching/internal/repository/postgres"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestMatchesExcludeDisabledPartners(t *testing.T) {
	dsn := os.Getenv("TEST_HISTORY_DATABASE_URL")
	if dsn == "" {
		t.Fatal("TEST_HISTORY_DATABASE_URL is not set; run against a migrated test database")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	// The viewer is between partner IDs, exercising both sides of the CASE.
	var users [5]int64
	for i := range users {
		err := db.QueryRowContext(ctx, `INSERT INTO public."user" (email, password_hash, is_disabled)
			VALUES ($1, 'test-hash', $2) RETURNING id`,
			fmt.Sprintf("matches-ban-%d-%d@example.com", time.Now().UnixNano(), i), i == 0 || i == 4).Scan(&users[i])
		if err != nil {
			t.Fatal(err)
		}
		defer db.ExecContext(ctx, `DELETE FROM public."user" WHERE id = $1`, users[i])
	}
	viewer := users[2]
	repo := postgres.NewMatchRepository(db)
	if _, err := repo.GetMatchID(ctx, viewer, users[1]); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("non-admin without match: error = %v", err)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO onlineconf.admin (user_id) VALUES ($1)`, viewer); err != nil {
		t.Fatal(err)
	}
	defer db.ExecContext(ctx, `DELETE FROM onlineconf.admin WHERE user_id = $1`, viewer)
	if id, err := repo.GetMatchID(ctx, viewer, users[1]); err != nil || id != 0 {
		t.Fatalf("admin without match: id = %d, error = %v", id, err)
	}
	if _, err := repo.GetMatchID(ctx, users[1], viewer); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("target admin must not grant viewer access: error = %v", err)
	}
	for i, partner := range users {
		if i == 2 {
			continue
		}
		if _, err := db.ExecContext(ctx, `INSERT INTO public."match" (first_user_id, second_user_id)
			VALUES (LEAST($1::bigint, $2::bigint), GREATEST($1::bigint, $2::bigint))`, viewer, partner); err != nil {
			t.Fatal(err)
		}
	}

	if id, err := repo.GetMatchID(ctx, viewer, users[1]); err != nil || id <= 0 {
		t.Fatalf("admin with match: id = %d, error = %v", id, err)
	}
	if id, err := repo.GetMatchID(ctx, users[1], viewer); err != nil || id <= 0 {
		t.Fatalf("non-admin with match: id = %d, error = %v", id, err)
	}
	first, total, next, err := repo.GetMatches(ctx, viewer, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(first) != 1 || first[0].UserID != users[3] || next == nil {
		t.Fatalf("first page = %+v, total = %d, next = %v", first, total, next)
	}
	second, total, next, err := repo.GetMatches(ctx, viewer, 1, next)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(second) != 1 || second[0].UserID != users[1] || next != nil {
		t.Fatalf("second page = %+v, total = %d, next = %v", second, total, next)
	}
	summary, err := repo.GetSummary(ctx, viewer)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Total != 2 || summary.New != 2 {
		t.Fatalf("summary = %+v, want total=2 new=2", summary)
	}
}
