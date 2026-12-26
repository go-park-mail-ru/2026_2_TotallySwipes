package redis_test

import (
	"context"
	"errors"
	"testing"
	"time"

	redisrepo "dating-app/services/matching/internal/repository/redis"
	"github.com/go-redis/redismock/v9"
)

func TestCityRepository(t *testing.T) {

	const key = "timepad:city:3159:москва"

	ctx := context.Background()
	failure := errors.New("redis unavailable")
	client, mock := redismock.NewClientMock()
	t.Cleanup(func() { _ = client.Close() })
	repo := redisrepo.NewCityRepository(client, time.Hour)

	mock.ExpectGet(key).RedisNil()
	mock.ExpectSet(key, int64(4400), time.Hour).SetVal("OK")
	mock.ExpectGet(key).SetVal("4400")
	mock.ExpectGet(key).SetErr(failure)
	mock.ExpectSet(key, int64(4400), time.Hour).SetErr(failure)

	if id, found, err := repo.GetCityID(ctx, "3159", "москва"); err != nil || found || id != 0 {
		t.Fatalf("empty cache: %d %v %v", id, found, err)
	}

	if err := repo.SaveCityID(ctx, "3159", "москва", 4400); err != nil {
		t.Fatal(err)
	}

	if id, found, err := repo.GetCityID(ctx, "3159", "москва"); err != nil || !found || id != 4400 {
		t.Fatalf("cached: %d %v %v", id, found, err)
	}

	if _, found, err := repo.GetCityID(ctx, "3159", "москва"); found || !errors.Is(err, failure) {
		t.Fatalf("get error: %v %v", found, err)
	}

	if err := repo.SaveCityID(ctx, "3159", "москва", 4400); !errors.Is(err, failure) {
		t.Fatalf("save error: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
