package redis_test

import (
	"context"
	"testing"
	"time"

	"dating-app/services/onlineconf/internal/model"
	redisrepo "dating-app/services/onlineconf/internal/repository/redis"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

type snapshotSource struct {
	snapshot *model.Snapshot
	reads    int
}

func (s *snapshotSource) Snapshot(context.Context) (*model.Snapshot, error) {
	s.reads++
	return s.snapshot, nil
}

func TestSnapshotUsesSharedRedisUntilExpiry(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = client.Close() })
	source := &snapshotSource{snapshot: &model.Snapshot{Revision: 1, Entries: []model.SnapshotEntry{
		{Scope: "profile", Name: "max_photos", Value: []byte("6"), ClientVisible: true},
		{Scope: "matching", Name: "events_limit", Value: []byte("10"), Include: []int64{42}},
	}}}
	first := redisrepo.NewSnapshotRepository(client, source)
	second := redisrepo.NewSnapshotRepository(client, source)

	snap, err := first.Get(t.Context(), nil, false)
	if err != nil || snap.Revision != 1 || len(snap.Entries) != 2 {
		t.Fatalf("cold snapshot: %+v, %v", snap, err)
	}

	snap, err = second.Get(t.Context(), nil, true)
	if err != nil || len(snap.Entries) != 1 || snap.Entries[0].Name != "max_photos" || source.reads != 1 {
		t.Fatalf("shared cache with visibility filter: %+v, %v, postgres reads %d", snap, err, source.reads)
	}

	snap, err = second.Get(t.Context(), []string{"matching.events_limit", "matching.unknown"}, false)
	if err != nil || len(snap.Entries) != 1 || snap.Entries[0].Include[0] != 42 || source.reads != 1 {
		t.Fatalf("shared cache with key filter: %+v, %v, postgres reads %d", snap, err, source.reads)
	}

	source.snapshot = &model.Snapshot{Revision: 2}
	server.FastForward(11 * time.Second)

	snap, err = second.Get(t.Context(), nil, true)
	if err != nil || snap.Revision != 2 || len(snap.Entries) != 0 || source.reads != 2 {
		t.Fatalf("snapshot after expiry: %+v, %v, postgres reads %d", snap, err, source.reads)
	}

	server.Close()
	if _, err := second.Get(t.Context(), nil, true); err == nil || source.reads != 2 {
		t.Fatalf("Redis outage must return an error without falling through to postgres, got %v", err)
	}
}
