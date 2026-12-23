package auth

import (
	. "dating-app/services/auth/internal/auth"
	"errors"
	"strings"
	"testing"
	"time"

	"dating-app/services/auth/internal/model"
)

func TestJWTIssuer_IssueAndParse(t *testing.T) {
	j := NewJWTIssuer("secret", 15*time.Minute)

	token, expiresAt, err := j.Issue(12, "sess")
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if d := time.Until(expiresAt); d < 14*time.Minute || d > 15*time.Minute {
		t.Errorf("expiresAt in %v, want ~15m", d)
	}

	userID, sessionID, err := j.Parse(token)
	if err != nil || userID != 12 || sessionID != "sess" {
		t.Fatalf("parse = %d, %q, %v", userID, sessionID, err)
	}
}

func TestJWTIssuer_ParseRejects(t *testing.T) {
	j := NewJWTIssuer("secret", time.Minute)
	token, _, _ := j.Issue(12, "sess")

	other := NewJWTIssuer("other-secret", time.Minute)
	if _, _, err := other.Parse(token); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("wrong secret: err = %v", err)
	}

	expired := NewJWTIssuer("secret", -time.Hour)
	old, _, _ := expired.Issue(12, "sess")
	if _, _, err := j.Parse(old); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("expired: err = %v", err)
	}

	if _, _, err := j.Parse("garbage"); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("garbage: err = %v", err)
	}
}

func TestRefreshTokens(t *testing.T) {
	a, _ := NewRefreshToken()
	b, _ := NewRefreshToken()
	if a == b || len(a) < 40 {
		t.Errorf("tokens must be random and long: %q %q", a, b)
	}
	firstHash := HashToken(a)
	secondHash := HashToken(a)

	if firstHash != secondHash {
		t.Error("hash must be deterministic")
	}

	if firstHash == a || len(firstHash) != 64 {
		t.Error("hash must be sha256 hex")
	}
	id, _ := NewSessionID()
	if len(id) != 32 {
		t.Errorf("session id = %q", id)
	}
}

func TestBcryptHasher(t *testing.T) {
	var h BcryptHasher

	hash, err := h.Hash("qwerty123")
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	if ok, err := h.Matches(hash, "qwerty123"); !ok || err != nil {
		t.Errorf("right password: %v, %v", ok, err)
	}
	if ok, err := h.Matches(hash, "wrong"); ok || err != nil {
		t.Errorf("wrong password: %v, %v", ok, err)
	}
	if _, err := h.Hash(strings.Repeat("я", 40)); !errors.Is(err, model.ErrPasswordTooLong) {
		t.Errorf("long password: err = %v", err)
	}
}
