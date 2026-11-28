package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"dating-app/services/onlineconf/internal/model"

	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/singleflight"
)

const (
	snapshotKey     = "onlineconf:snapshot:v1"
	snapshotTTL     = 10 * time.Second
	snapshotTimeout = 2 * time.Second
)

type SnapshotSource interface {
	Snapshot(ctx context.Context) (*model.Snapshot, error)
}

type SnapshotRepository struct {
	rdb    *redis.Client
	source SnapshotSource
	load   singleflight.Group
}

func NewSnapshotRepository(rdb *redis.Client, source SnapshotSource) *SnapshotRepository {
	return &SnapshotRepository{rdb: rdb, source: source}
}

func (r *SnapshotRepository) Get(ctx context.Context, keys []string, clientVisibleOnly bool) (*model.Snapshot, error) {
	snap, err := r.read(ctx, keys, clientVisibleOnly)
	if err != nil || snap != nil {
		return snap, err
	}

	load := r.load.DoChan(snapshotKey, func() (any, error) {
		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), snapshotTimeout)
		defer cancel()

		exists, err := r.rdb.Exists(loadCtx, snapshotKey).Result()
		if err != nil {
			return nil, fmt.Errorf("check snapshot in redis: %w", err)
		}
		if exists == 1 {
			return nil, nil
		}

		start := time.Now()
		snap, err := r.source.Snapshot(loadCtx)
		if err != nil {
			return nil, fmt.Errorf("load snapshot from postgres: %w", err)
		}
		return nil, r.write(loadCtx, snap, start)
	})

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case loaded := <-load:
		if loaded.Err != nil {
			return nil, loaded.Err
		}
	}

	snap, err = r.read(ctx, keys, clientVisibleOnly)
	if err == nil && snap == nil {
		err = errors.New("snapshot evicted during refresh")
	}
	return snap, err
}

func (r *SnapshotRepository) read(ctx context.Context, keys []string, visible bool) (*model.Snapshot, error) {
	filter := "keys"
	if visible {
		filter = "visible"
	} else if len(keys) == 0 {
		filter = "all"
	}

	args := make([]any, 0, 1+len(keys))
	args = append(args, filter)
	for _, key := range keys {
		args = append(args, key)
	}

	values, err := readSnapshot.Run(ctx, r.rdb, []string{snapshotKey}, args...).StringSlice()
	if err != nil {
		return nil, fmt.Errorf("read snapshot from redis: %w", err)
	}
	if len(values) == 0 {
		return nil, nil
	}

	revision, err := strconv.ParseInt(values[0], 10, 64)
	if err != nil || revision <= 0 {
		return nil, errors.New("invalid snapshot revision in redis")
	}

	snap := &model.Snapshot{Revision: revision, Entries: make([]model.SnapshotEntry, 0, len(values)-1)}
	for _, value := range values[1:] {
		var entry model.SnapshotEntry
		if err := json.Unmarshal([]byte(value), &entry); err != nil {
			return nil, fmt.Errorf("decode snapshot entry: %w", err)
		}
		snap.Entries = append(snap.Entries, entry)
	}
	return snap, nil
}

func (r *SnapshotRepository) write(ctx context.Context, snap *model.Snapshot, start time.Time) error {
	visible := make([]string, 0, len(snap.Entries))
	args := make([]any, 3, 3+2*len(snap.Entries))
	for _, entry := range snap.Entries {
		key := entry.Scope + "." + entry.Name
		if entry.ClientVisible {
			visible = append(visible, key)
		}
		data, err := json.Marshal(entry)
		if err != nil {
			return fmt.Errorf("encode snapshot entry %s: %w", key, err)
		}
		args = append(args, key, data)
	}
	visibleJSON, err := json.Marshal(visible)
	if err != nil {
		return fmt.Errorf("encode visible snapshot keys: %w", err)
	}
	ttl := snapshotTTL - time.Since(start)
	if ttl.Milliseconds() <= 0 {
		return errors.New("snapshot expired during refresh")
	}
	args[0], args[1], args[2] = ttl.Milliseconds(), snap.Revision, visibleJSON

	if err := writeSnapshot.Run(ctx, r.rdb, []string{snapshotKey}, args...).Err(); err != nil {
		return fmt.Errorf("write snapshot to redis: %w", err)
	}
	return nil
}

var readSnapshot = redis.NewScript(`
local revision = redis.call('HGET', KEYS[1], ':revision')
if not revision then return {} end

local result = {revision}
local keys
local first = 1
if ARGV[1] == 'visible' then
    keys = cjson.decode(redis.call('HGET', KEYS[1], ':visible'))
elseif ARGV[1] == 'all' then
    keys = redis.call('HKEYS', KEYS[1])
else
    keys = ARGV
    first = 2
end

for i = first, #keys do
    local key = keys[i]
    if key:sub(1, 1) ~= ':' then
        local value = redis.call('HGET', KEYS[1], key)
        if value then table.insert(result, value) end
    end
end
return result
`)

var writeSnapshot = redis.NewScript(`
if redis.call('EXISTS', KEYS[1]) == 1 then return 0 end

redis.call('HSET', KEYS[1], ':revision', ARGV[2], ':visible', ARGV[3])
for i = 4, #ARGV, 2 do
    redis.call('HSET', KEYS[1], ARGV[i], ARGV[i + 1])
end
redis.call('PEXPIRE', KEYS[1], ARGV[1])
return 1
`)
