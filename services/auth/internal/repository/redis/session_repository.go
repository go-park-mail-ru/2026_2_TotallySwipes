package redis

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"

	"dating-app/services/auth/internal/model"
)

func sessionKey(id string) string { return "refresh:session:" + id }

func sessionHashKey(hash string) string { return "refresh:hash:" + hash }

// revokeScript отзывает только активную сессию и не создаёт заново истёкший ключ
var revokeScript = redis.NewScript(`
if redis.call('HGET', KEYS[1], 'revoked') == '0' then
	redis.call('HSET', KEYS[1], 'revoked', '1')
	return 1
end
return 0`)

type SessionRepo struct {
	rdb *redis.Client
}

func NewSessionRepository(rdb *redis.Client) *SessionRepo {
	return &SessionRepo{rdb: rdb}
}

// Create сохраняет сессию и индекс её токена в Redis с одинаковым сроком истечения.
func (r *SessionRepo) Create(ctx context.Context, s *model.Session) error {
	if s == nil {
		return fmt.Errorf("create session: input is nil")
	}

	_, err := createSessionScript.Run(ctx, r.rdb, []string{sessionKey(s.ID), sessionHashKey(s.TokenHash), userGenerationKey(s.UserID)},
		s.UserID, s.TokenHash, s.ExpiresAt.Unix(), boolToFlag(s.Revoked), s.ID).Result()
	if err != nil {
		return fmt.Errorf("create session id=%s: %w", s.ID, err)
	}
	return nil
}

// GetByTokenHash находит refresh-сессию по хешу токена.
func (r *SessionRepo) GetByTokenHash(ctx context.Context, tokenHash string) (*model.Session, error) {
	id, err := r.rdb.Get(ctx, sessionHashKey(tokenHash)).Result()
	if errors.Is(err, redis.Nil) {
		return nil, model.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get session by hash: %w", err)
	}

	return r.GetByID(ctx, id)
}

func (r *SessionRepo) GetByID(ctx context.Context, id string) (*model.Session, error) {

	fields, err := r.rdb.HGetAll(ctx, sessionKey(id)).Result()
	if err != nil {
		return nil, fmt.Errorf("get session id=%s: %w", id, err)
	}
	if len(fields) == 0 {
		return nil, model.ErrNotFound
	}

	userID, err := strconv.ParseInt(fields["user_id"], 10, 64)
	if err != nil {
		return nil, fmt.Errorf("get session id=%s: bad user_id: %w", id, err)
	}
	expiresAt, err := strconv.ParseInt(fields["expires_at"], 10, 64)
	if err != nil {
		return nil, fmt.Errorf("get session id=%s: bad expires_at: %w", id, err)
	}

	generation, err := r.rdb.Get(ctx, userGenerationKey(userID)).Result()

	if errors.Is(err, redis.Nil) {
		generation = "0"
	} else if err != nil {
		return nil, fmt.Errorf("get session generation: %w", err)
	}

	sessionGeneration := fields["generation"]

	if sessionGeneration == "" {
		sessionGeneration = "0"
	}

	return &model.Session{
		ID:        id,
		UserID:    userID,
		TokenHash: fields["token_hash"],
		ExpiresAt: time.Unix(expiresAt, 0),
		Revoked:   fields["revoked"] == "1" || sessionGeneration != generation,
	}, nil
}

// Revoke атомарно отзывает сессию; true, только если её отозвал именно этот вызов
func (r *SessionRepo) Revoke(ctx context.Context, id string) (bool, error) {
	n, err := revokeScript.Run(ctx, r.rdb, []string{sessionKey(id)}).Int()
	if err != nil {
		return false, fmt.Errorf("revoke session id=%s: %w", id, err)
	}
	return n == 1, nil
}

func boolToFlag(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func userGenerationKey(userID int64) string {
	return "refresh:user_generation:" + strconv.FormatInt(userID, 10)
}

// Отзыв меняет поколение сессий пользователя; старые сессии больше не принимаются.
// Ключ не истекает: иначе старые сессии поколения 0 могли бы снова стать активными.
func (r *SessionRepo) RevokeAll(ctx context.Context, userID int64) error {

	if err := r.rdb.Incr(ctx, userGenerationKey(userID)).Err(); err != nil {
		return fmt.Errorf("revoke user sessions: %w", err)
	}

	return nil
}

// Создание сессии и чтение поколения выполняются атомарно относительно RevokeAll.
var createSessionScript = redis.NewScript(`
local generation = redis.call('GET', KEYS[3]) or '0'
redis.call('HSET', KEYS[1],
    'user_id', ARGV[1], 'token_hash', ARGV[2], 'expires_at', ARGV[3],
    'revoked', ARGV[4], 'generation', generation)
redis.call('EXPIREAT', KEYS[1], ARGV[3])
redis.call('SET', KEYS[2], ARGV[5])
redis.call('EXPIREAT', KEYS[2], ARGV[3])
return 1`)
