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

	"dating-app/internal/model"
	postgres "dating-app/internal/repository/postgres"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestMatchRepositoryGetMatches(t *testing.T) {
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
	users := postgres.NewUserRepository(db)
	profiles := postgres.NewProfileRepository(db)
	swipes := postgres.NewSwipeRepository(db)
	matches := postgres.NewMatchRepository(db)

	createUser := func(email, name string, withPhoto bool) int64 {
		t.Helper()
		id, err := users.CreateUser(ctx, &model.UserInput{Email: email, PasswordHash: "test-hash"})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.ExecContext(ctx, `DELETE FROM "user" WHERE id=$1`, id) })
		birth := time.Now().AddDate(-25, -1, 0)
		if err := profiles.PatchProfile(ctx, id, &model.ProfilePatch{Name: &name, BirthDate: &birth}); err != nil {
			t.Fatal(err)
		}
		if withPhoto {
			for i := range 2 {
				if err := profiles.AddPhoto(ctx, id, fmt.Sprintf("match/%d-%d.jpg", id, i), model.MaxPhotos); err != nil {
					t.Fatal(err)
				}
			}
		}
		return id
	}
	swipe := func(author, target int64, action model.SwipeAction) {
		t.Helper()
		if err := swipes.SaveSwipeAndMatch(ctx, &model.Swipe{AuthorID: author, TargetID: target, Action: action}); err != nil {
			t.Fatal(err)
		}
	}
	matchID := func(a, b int64) int64 {
		t.Helper()
		var id int64
		if err := db.QueryRowContext(ctx, `SELECT id FROM match WHERE first_user_id = LEAST($1::bigint, $2::bigint) AND second_user_id = GREATEST($1::bigint, $2::bigint)`, a, b).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	setPsycho := func(userID int64, score float64) {
		t.Helper()
		_, err := db.ExecContext(ctx, `
			INSERT INTO profile_psycho (profile_id, revision, openness, conscientiousness, extraversion, agreeableness, neuroticism)
			SELECT p.id, COALESCE((SELECT max(revision) FROM profile_psycho WHERE profile_id = p.id), 0) + 1, $2, $2, $2, $2, $2
			FROM profile AS p WHERE p.user_id = $1`, userID, score)
		if err != nil {
			t.Fatal(err)
		}
	}

	viewer := createUser("match-viewer@example.com", "Viewer", true)
	first := createUser("match-first@example.com", "First", true)
	second := createUser("match-second@example.com", "Second", false)
	oneSided := createUser("match-one-sided@example.com", "OneSided", true)
	stranger := createUser("match-stranger@example.com", "Stranger", true)

	setPsycho(first, 0.4)

	swipe(viewer, first, model.SwipeLike)
	swipe(first, viewer, model.SwipeSuperLike)
	swipe(second, viewer, model.SwipeLike)
	swipe(viewer, second, model.SwipeLike)
	swipe(viewer, oneSided, model.SwipeLike)
	swipe(stranger, first, model.SwipeLike)
	swipe(first, stranger, model.SwipeLike)
	firstMatch, secondMatch := matchID(viewer, first), matchID(viewer, second)
	summary := func(userID int64, wantTotal, wantNew int) {
		t.Helper()
		s, err := matches.GetSummary(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		if s.Total != wantTotal || s.New != wantNew {
			t.Fatalf("summary user %d = %+v, want total %d new %d", userID, *s, wantTotal, wantNew)
		}
	}
	summary(viewer, 2, 2)

	if err := matches.MarkSeen(ctx, viewer, firstMatch); err != nil {
		t.Fatal(err)
	}
	if err := matches.MarkSeen(ctx, viewer, firstMatch); err != nil {
		t.Fatalf("repeated mark seen: %v", err)
	}
	if err := matches.MarkSeen(ctx, oneSided, firstMatch); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("mark seen by outsider: %v, want ErrNotFound", err)
	}
	summary(viewer, 2, 1)
	summary(first, 2, 2)
	summary(oneSided, 0, 0)
	if partner, _, _, err := matches.GetMatches(ctx, first, 10, nil); err != nil || len(partner) != 2 || !partner[1].IsNew {
		t.Fatalf("partner matches = %+v, err = %v; viewer's view must not affect partner", partner, err)
	}

	all, total, next, err := matches.GetMatches(ctx, viewer, 10, nil)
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
	if want := []int64{second, first}; !slices.Equal(ids, want) || all[0].ID != secondMatch || all[1].ID != firstMatch {
		t.Fatalf("matched users = %v, want %v", ids, want)
	}
	if m := all[1]; m.Name == nil || *m.Name != "First" || m.BirthDate == nil || m.PhotoKey == nil ||
		*m.PhotoKey != fmt.Sprintf("match/%d-0.jpg", first) || m.CreatedAt.IsZero() || m.IsNew ||
		m.Psycho.Openness == nil || *m.Psycho.Neuroticism != 0.4 {
		t.Fatalf("unexpected first match: %+v", m)
	}
	if m := all[0]; m.Name == nil || *m.Name != "Second" || m.PhotoKey != nil || !m.IsNew || m.Psycho.Openness != nil {
		t.Fatalf("unexpected second match: %+v", m)
	}

	// The flag follows saved locations, including changes after the match was created.
	for _, tc := range []struct {
		name        string
		viewerCity  string
		partnerCity string
		want        bool
	}{
		{"both missing", "", "", false},
		{"viewer missing", "", "Москва", false},
		{"partner missing", "Москва", "", false},
		{"same city", "Москва", "Москва", true},
		{"normalized city", " Москва ", "москва", true},
		{"different cities", "Москва", "Казань", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for id, city := range map[int64]string{viewer: tc.viewerCity, first: tc.partnerCity} {
				if _, err := db.ExecContext(ctx, `DELETE FROM user_location WHERE user_id=$1`, id); err != nil {
					t.Fatal(err)
				}
				if city != "" {
					if _, err := db.ExecContext(ctx, `INSERT INTO user_location (user_id, city, coordinates)
						VALUES ($1, $2, ST_SetSRID(ST_MakePoint(37.6, 55.7), 4326)::geography)`, id, city); err != nil {
						t.Fatal(err)
					}
				}
			}
			for _, id := range []int64{viewer, first} {
				items, _, _, err := matches.GetMatches(ctx, id, 10, nil)
				if err != nil {
					t.Fatal(err)
				}
				found := false
				for _, item := range items {
					if item.ID == firstMatch {
						found = true
						if item.CanMeetup != tc.want {
							t.Fatalf("user %d can_meetup=%v, want %v", id, item.CanMeetup, tc.want)
						}
					}
				}
				if !found {
					t.Fatal("match missing from results")
				}
			}
		})
	}

	page, total, next, err := matches.GetMatches(ctx, viewer, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(page) != 1 || page[0].UserID != second || next == nil || *next != page[0].ID {
		t.Fatalf("first page = %+v, next = %v", page, next)
	}
	page, _, next, err = matches.GetMatches(ctx, viewer, 1, next)
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 1 || page[0].UserID != first || next != nil {
		t.Fatalf("second page = %+v, next = %v", page, next)
	}

	empty, total, next, err := matches.GetMatches(ctx, oneSided, 10, nil)
	if err != nil {
		t.Fatal(err)
	}
	if empty == nil || len(empty) != 0 || total != 0 || next != nil {
		t.Fatalf("one-sided like matches = %+v, next = %v", empty, next)
	}
}
