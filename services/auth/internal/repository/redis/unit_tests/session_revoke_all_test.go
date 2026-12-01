package redis_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"dating-app/services/auth/internal/model"
)

func TestRevokeAllSessions(t *testing.T) {

	repo, _ := newTestSessionRepo(t)
	ctx := context.Background()
	for _, session := range []model.Session{
		{ID: "first", UserID: 42, TokenHash: "first-hash", ExpiresAt: time.Now().Add(time.Hour)},
		{ID: "second", UserID: 42, TokenHash: "second-hash", ExpiresAt: time.Now().Add(time.Hour)},
		{ID: "other-user", UserID: 43, TokenHash: "other-hash", ExpiresAt: time.Now().Add(time.Hour)},
	} {

		if err := repo.Create(ctx, &session); err != nil {
			t.Fatal(err)
		}
	}

	if err := repo.RevokeAll(ctx, 42); err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{"first", "second", "other-user"} {

		session, err := repo.GetByID(ctx, id)

		if err != nil || session.Revoked != (id != "other-user") {
			t.Fatalf("session=%+v err=%v", session, err)
		}
	}

	refresh, err := repo.GetByTokenHash(ctx, "first-hash")

	if err != nil || !refresh.Revoked {
		t.Fatalf("revoked refresh accepted: session=%+v err=%v", refresh, err)
	}

	if err := repo.Create(ctx, &model.Session{ID: "new-login", UserID: 42, TokenHash: "new-hash", ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}

	session, err := repo.GetByID(ctx, "new-login")

	if err != nil || session.Revoked {
		t.Fatalf("new session rejected: session=%+v err=%v", session, err)
	}

	old, err := repo.GetByID(ctx, "first")

	if err != nil || !old.Revoked {
		t.Fatalf("old session reactivated: session=%+v err=%v", old, err)
	}
}

func TestRevokeLegacySession(t *testing.T) {

	repo, mr := newTestSessionRepo(t)
	mr.HSet("refresh:session:legacy", "user_id", "42", "token_hash", "legacy-hash", "expires_at", strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10), "revoked", "0")

	if err := repo.RevokeAll(context.Background(), 42); err != nil {
		t.Fatal(err)
	}

	session, err := repo.GetByID(context.Background(), "legacy")

	if err != nil || !session.Revoked {
		t.Fatalf("legacy session accepted: session=%+v err=%v", session, err)
	}
}

func TestRevokeAllStorageFailure(t *testing.T) {

	repo, mr := newTestSessionRepo(t)
	mr.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	if err := repo.RevokeAll(ctx, 42); err == nil {
		t.Fatal("redis failure ignored")
	}
}
