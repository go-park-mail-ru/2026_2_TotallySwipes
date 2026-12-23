//go:build integration

package postgres_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"dating-app/services/matching/internal/model"
	"dating-app/services/matching/internal/repository/postgres"
	"github.com/google/uuid"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestMatchRepository(t *testing.T) {
	dsn := os.Getenv("TEST_HISTORY_DATABASE_URL")
	if dsn == "" {
		t.Fatal("TEST_HISTORY_DATABASE_URL is not set; run make test-integration")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	swipes := postgres.NewSwipeRepository(db)
	matches := postgres.NewMatchRepository(db)
	run := time.Now().UnixNano()

	// Пользователь с пустой анкетой, как после регистрации в Auth; запросам Matching поля анкеты не нужны.
	type user struct{ id, profileID int64 }
	createUser := func(name string) user {
		t.Helper()
		var u user
		if err := db.QueryRowContext(ctx, `INSERT INTO "user" (email, password_hash) VALUES ($1, 'test-hash') RETURNING id`,
			fmt.Sprintf("match-%s-%d@example.com", name, run)).Scan(&u.id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			db.ExecContext(ctx, `DELETE FROM superlike_operation WHERE swipe_operation_id IN (SELECT id FROM swipe_operation WHERE user_id=$1 OR target_user_id=$1)`, u.id)
			db.ExecContext(ctx, `DELETE FROM swipe_operation WHERE user_id=$1 OR target_user_id=$1`, u.id)
			db.ExecContext(ctx, `DELETE FROM superlike_wallet WHERE user_id=$1`, u.id)
			db.ExecContext(ctx, `DELETE FROM "user" WHERE id=$1`, u.id)
		})
		if err := db.QueryRowContext(ctx, `INSERT INTO profile (user_id) VALUES ($1) RETURNING id`, u.id).Scan(&u.profileID); err != nil {
			t.Fatal(err)
		}
		return u
	}
	swipe := func(author, target user, action model.SwipeAction) int64 {
		t.Helper()
		if action == model.SwipeSuperLike {
			if _, err := db.ExecContext(ctx, `INSERT INTO superlike_wallet (user_id,balance,version) VALUES ($1,5,1) ON CONFLICT DO NOTHING`, author.id); err != nil {
				t.Fatal(err)
			}
		}

		result, err := swipes.SaveSwipeAndMatch(ctx, &model.Swipe{AuthorID: author.id, TargetID: target.id, Action: action, IdempotencyKey: uuid.NewString()}, author.profileID, target.profileID)

		if err != nil {
			t.Fatal(err)
		}

		if result.Match == nil {
			return 0
		}

		return result.Match.MatchID
	}
	assertCreation := func(matchID int64, wantReason model.MatchCreationReason, wantInitiator int64) {
		t.Helper()

		var reason model.MatchCreationReason
		var initiator int64

		err := db.QueryRowContext(ctx, `SELECT creation_reason, initiator_user_id FROM match WHERE id = $1`, matchID).Scan(&reason, &initiator)

		if err != nil {
			t.Fatal(err)
		}

		if reason != wantReason || initiator != wantInitiator {
			t.Fatalf("match %d creation = (%q, %d), want (%q, %d)", matchID, reason, initiator, wantReason, wantInitiator)
		}
	}

	summary := func(u user, wantTotal, wantNew int) {
		t.Helper()
		s, err := matches.GetSummary(ctx, u.id)
		if err != nil {
			t.Fatal(err)
		}
		if s.Total != wantTotal || s.New != wantNew {
			t.Fatalf("summary user %d = %+v, want total %d new %d", u.id, *s, wantTotal, wantNew)
		}
	}

	viewer, first, second := createUser("viewer"), createUser("first"), createUser("second")
	oneSided, stranger := createUser("one-sided"), createUser("stranger")

	// Мэтч появляется только на встречную положительную реакцию.
	if id := swipe(viewer, first, model.SwipeLike); id != 0 {
		t.Fatalf("one-way like created match %d", id)
	}
	firstMatch := swipe(first, viewer, model.SwipeSuperLike)
	if firstMatch == 0 {
		t.Fatal("mutual like did not create match")
	}
	assertCreation(firstMatch, model.MatchCreationReasonSuperLike, first.id)

	if repeatedID := swipe(viewer, first, model.SwipeLike); repeatedID != firstMatch {
		t.Fatalf("repeated swipe returned match %d, want %d", repeatedID, firstMatch)
	}

	assertCreation(firstMatch, model.MatchCreationReasonSuperLike, first.id)

	swipe(second, viewer, model.SwipeLike)
	secondMatch := swipe(viewer, second, model.SwipeLike)
	if secondMatch == 0 || secondMatch <= firstMatch {
		t.Fatalf("second match id = %d, first = %d", secondMatch, firstMatch)
	}
	assertCreation(secondMatch, model.MatchCreationReasonMutualLike, viewer.id)

	if id := swipe(viewer, oneSided, model.SwipeLike); id != 0 {
		t.Fatalf("one-sided like created match %d", id)
	}
	swipe(stranger, first, model.SwipeLike)
	swipe(first, stranger, model.SwipeLike)
	if id := swipe(oneSided, viewer, model.SwipeDislike); id != 0 {
		t.Fatalf("dislike created match %d", id)
	}

	summary(viewer, 2, 2)

	t.Run("mark seen", func(t *testing.T) {
		if err := matches.MarkSeen(ctx, viewer.id, firstMatch); err != nil {
			t.Fatal(err)
		}
		if err := matches.MarkSeen(ctx, viewer.id, firstMatch); err != nil {
			t.Fatalf("repeated mark seen: %v", err)
		}
		if err := matches.MarkSeen(ctx, oneSided.id, firstMatch); !errors.Is(err, model.ErrNotFound) {
			t.Fatalf("mark seen by outsider: %v, want ErrNotFound", err)
		}
		summary(viewer, 2, 1)
		summary(first, 2, 2)
		summary(oneSided, 0, 0)
		// Просмотр одним участником не меняет флаг у второго.
		partner, _, _, err := matches.GetMatches(ctx, first.id, 10, nil)
		if err != nil || len(partner) != 2 || !partner[1].IsNew {
			t.Fatalf("partner matches = %+v, err = %v", partner, err)
		}
	})

	t.Run("list", func(t *testing.T) {
		all, total, next, err := matches.GetMatches(ctx, viewer.id, 10, nil)
		if err != nil {
			t.Fatal(err)
		}
		if total != 2 || next != nil {
			t.Fatalf("total = %d, next cursor = %v; want 2, nil", total, next)
		}
		var ids []int64
		for _, m := range all {
			ids = append(ids, m.UserID)
		}
		if want := []int64{second.id, first.id}; !slices.Equal(ids, want) || all[0].ID != secondMatch || all[1].ID != firstMatch {
			t.Fatalf("matched users = %v, want %v (newest first)", ids, want)
		}
		if all[0].IsNew != true || all[1].IsNew != false || all[1].CreatedAt.IsZero() {
			t.Fatalf("unexpected flags: %+v", all)
		}
	})

	t.Run("pagination", func(t *testing.T) {
		page, total, next, err := matches.GetMatches(ctx, viewer.id, 1, nil)
		if err != nil {
			t.Fatal(err)
		}
		if total != 2 || len(page) != 1 || page[0].UserID != second.id || next == nil || *next != page[0].ID {
			t.Fatalf("first page = %+v, next = %v", page, next)
		}
		page, _, next, err = matches.GetMatches(ctx, viewer.id, 1, next)
		if err != nil {
			t.Fatal(err)
		}
		if len(page) != 1 || page[0].UserID != first.id || next != nil {
			t.Fatalf("second page = %+v, next = %v", page, next)
		}
	})

	t.Run("one-sided like has no matches", func(t *testing.T) {
		empty, total, next, err := matches.GetMatches(ctx, oneSided.id, 10, nil)
		if err != nil {
			t.Fatal(err)
		}
		if empty == nil || len(empty) != 0 || total != 0 || next != nil {
			t.Fatalf("matches = %+v, total = %d, next = %v", empty, total, next)
		}
	})

	t.Run("participants and match id", func(t *testing.T) {
		pair, err := matches.GetParticipants(ctx, viewer.id, firstMatch)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(pair[:], viewer.id) || !slices.Contains(pair[:], first.id) {
			t.Fatalf("participants = %v", pair)
		}
		if _, err := matches.GetParticipants(ctx, oneSided.id, firstMatch); !errors.Is(err, model.ErrNotFound) {
			t.Fatalf("outsider participants: %v, want ErrNotFound", err)
		}
		if id, err := matches.GetMatchID(ctx, first.id, viewer.id); err != nil || id != firstMatch {
			t.Fatalf("match id = %d, err = %v; want %d", id, err, firstMatch)
		}
		if _, err := matches.GetMatchID(ctx, viewer.id, oneSided.id); !errors.Is(err, model.ErrNotFound) {
			t.Fatalf("match id without match: %v, want ErrNotFound", err)
		}
	})

	t.Run("blocked partner is hidden", func(t *testing.T) {
		if _, err := db.ExecContext(ctx, `UPDATE "user" SET is_disabled = TRUE WHERE id = $1`, second.id); err != nil {
			t.Fatal(err)
		}
		all, total, _, err := matches.GetMatches(ctx, viewer.id, 10, nil)
		if err != nil {
			t.Fatal(err)
		}
		if total != 1 || len(all) != 1 || all[0].UserID != first.id {
			t.Fatalf("matches with blocked partner = %+v, total = %d", all, total)
		}
		summary(viewer, 1, 0)
	})
}
