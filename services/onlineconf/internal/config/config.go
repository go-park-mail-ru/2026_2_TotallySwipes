// Package config читает настройки сервиса из окружения (см. deploy/env/onlineconf.env.example).
package config

import (
	"errors"
	"log/slog"
	"strconv"
	"time"
)

type Config struct {
	MetricsAddr              string
	MetricsReadHeaderTimeout time.Duration
	GRPCPort                 string
	DatabaseURL              string
	RedisAddr                string
	ConnectTimeout           time.Duration
	ShutdownTimeout          time.Duration
	LogDir                   string
	LogLevel                 slog.Level
}

func Load() (*Config, error) {

	var r envReader

	cfg := &Config{
		MetricsAddr:              r.str("METRICS_ADDR", "9091"),
		MetricsReadHeaderTimeout: r.positiveDuration("METRICS_READ_HEADER_TIMEOUT", 5*time.Second),
		GRPCPort:                 r.str("GRPC_PORT", "50051"),
		DatabaseURL:              r.required("DATABASE_URL"),
		RedisAddr:                r.str("REDIS_ADDR", "redis:6379"),
		ConnectTimeout:           r.positiveDuration("CONNECT_TIMEOUT", 5*time.Second),
		ShutdownTimeout:          r.positiveDuration("SHUTDOWN_TIMEOUT", 10*time.Second),
		LogDir:                   r.str("LOG_DIR", "./logs/onlineconf"),
	}

	metricsPort, metricsErr := strconv.Atoi(cfg.MetricsAddr)

	if metricsErr != nil || metricsPort < 1 || metricsPort > 65535 {
		r.fail("METRICS_ADDR", cfg.MetricsAddr, errors.New("must be an integer between 1 and 65535"))
	}

	port, err := strconv.Atoi(cfg.GRPCPort)

	if err != nil || port < 1 || port > 65535 {
		r.fail("GRPC_PORT", cfg.GRPCPort, errors.New("must be between 1 and 65535"))
	}

	level := r.str("LOG_LEVEL", "info")

	if err := cfg.LogLevel.UnmarshalText([]byte(level)); err != nil {
		r.fail("LOG_LEVEL", level, err)
	}

	if err := r.err(); err != nil {
		return nil, err
	}

	return cfg, nil
}
