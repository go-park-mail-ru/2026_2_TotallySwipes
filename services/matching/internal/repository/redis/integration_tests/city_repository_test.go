//go:build integration

package redis_test

import (
	"context"
	"testing"
	"time"

	redisrepo "dating-app/services/matching/internal/repository/redis"
)

func TestCityCacheKeepsValueWithTTL(t *testing.T) {

	ctx := context.Background()
	client := realRedis(t)
	repo := redisrepo.NewCityRepository(client, 365*24*time.Hour)

	if err := repo.SaveCityID(ctx, "3159", "орел", 4650); err != nil {
		t.Fatal(err)
	}

	id, found, err := repo.GetCityID(ctx, "3159", "орел")

	if err != nil || !found || id != 4650 {
		t.Fatalf("cached: %d %v %v", id, found, err)
	}

	if ttl := client.TTL(ctx, "timepad:city:3159:орел").Val(); ttl < 364*24*time.Hour {
		t.Fatalf("ttl = %s", ttl)
	}
}
