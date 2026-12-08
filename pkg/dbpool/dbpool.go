// Package dbpool задаёт лимиты пула database/sql из env.
// По умолчанию database/sql не ограничивает число соединений, и сервис может
// занять все max_connections. Лимиты согласованы с CONNECTION LIMIT в db/security/roles.sql.
package dbpool

import (
	"database/sql"
	"fmt"
	"os"
	"strconv"
	"time"
)

// Limits — параметры пула одного сервиса.
type Limits struct {
	MaxOpen     int
	MaxIdle     int
	MaxLifetime time.Duration
	MaxIdleTime time.Duration
}

// Defaults возвращает лимиты по умолчанию для пула из maxOpen соединений.
func Defaults(maxOpen int) Limits {
	return Limits{
		MaxOpen: maxOpen,
		MaxIdle: maxOpen,
		// переподключаемся раз в 30 минут, в том числе после пересоздания контейнера БД
		MaxLifetime: 30 * time.Minute,
		MaxIdleTime: 5 * time.Minute,
	}
}

// FromEnv читает DB_MAX_OPEN_CONNS, DB_MAX_IDLE_CONNS, DB_CONN_MAX_LIFETIME
// и DB_CONN_MAX_IDLE_TIME поверх Defaults(defaultMaxOpen).
func FromEnv(defaultMaxOpen int) (Limits, error) {
	limits := Defaults(defaultMaxOpen)
	var err error

	if limits.MaxOpen, err = positiveInt("DB_MAX_OPEN_CONNS", limits.MaxOpen); err != nil {
		return Limits{}, err
	}

	limits.MaxIdle = limits.MaxOpen

	if limits.MaxIdle, err = positiveInt("DB_MAX_IDLE_CONNS", limits.MaxIdle); err != nil {
		return Limits{}, err
	}

	if limits.MaxIdle > limits.MaxOpen {
		return Limits{}, fmt.Errorf("DB_MAX_IDLE_CONNS (%d) must not exceed DB_MAX_OPEN_CONNS (%d)", limits.MaxIdle, limits.MaxOpen)
	}

	if limits.MaxLifetime, err = positiveDuration("DB_CONN_MAX_LIFETIME", limits.MaxLifetime); err != nil {
		return Limits{}, err
	}

	if limits.MaxIdleTime, err = positiveDuration("DB_CONN_MAX_IDLE_TIME", limits.MaxIdleTime); err != nil {
		return Limits{}, err
	}

	return limits, nil
}

// Apply устанавливает лимиты пулу.
func Apply(db *sql.DB, limits Limits) {
	db.SetMaxOpenConns(limits.MaxOpen)
	db.SetMaxIdleConns(limits.MaxIdle)
	db.SetConnMaxLifetime(limits.MaxLifetime)
	db.SetConnMaxIdleTime(limits.MaxIdleTime)
}

// Configure читает лимиты из окружения и применяет их к пулу.
func Configure(db *sql.DB, defaultMaxOpen int) (Limits, error) {
	limits, err := FromEnv(defaultMaxOpen)
	if err != nil {
		return Limits{}, err
	}

	Apply(db, limits)
	return limits, nil
}

func positiveInt(name string, fallback int) (int, error) {
	raw, ok := os.LookupEnv(name)
	if !ok || raw == "" {
		return fallback, nil
	}

	value, err := strconv.Atoi(raw)
	if err != nil || value < 1 {
		return 0, fmt.Errorf("%s must be a positive integer, got %q", name, raw)
	}

	return value, nil
}

func positiveDuration(name string, fallback time.Duration) (time.Duration, error) {
	raw, ok := os.LookupEnv(name)
	if !ok || raw == "" {
		return fallback, nil
	}

	value, err := time.ParseDuration(raw)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("%s must be a positive duration, got %q", name, raw)
	}

	return value, nil
}
