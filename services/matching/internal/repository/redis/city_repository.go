package redis

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// CityRepository кеширует идентификаторы городов из справочника Timepad.
type CityRepository struct {
	rdb *redis.Client
	ttl time.Duration
}

func NewCityRepository(rdb *redis.Client, ttl time.Duration) *CityRepository {

	return &CityRepository{rdb: rdb, ttl: ttl}
}

func cityKey(countryID, name string) string {

	return "timepad:city:" + countryID + ":" + name
}

// GetCityID возвращает false без ошибки, если города в кеше нет
func (r *CityRepository) GetCityID(ctx context.Context, countryID, name string) (int64, bool, error) {

	id, err := r.rdb.Get(ctx, cityKey(countryID, name)).Int64()

	if errors.Is(err, redis.Nil) {
		return 0, false, nil
	}

	if err != nil {
		return 0, false, fmt.Errorf("get city ID: %w", err)
	}

	return id, true, nil
}

func (r *CityRepository) SaveCityID(ctx context.Context, countryID, name string, id int64) error {

	if err := r.rdb.Set(ctx, cityKey(countryID, name), id, r.ttl).Err(); err != nil {
		return fmt.Errorf("save city ID: %w", err)
	}

	return nil
}
