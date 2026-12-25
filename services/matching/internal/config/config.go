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
	Database                 DatabaseConfig
	Redis                    RedisConfig
	ProfileGRPCAddr          string
	ChatGRPCAddr             string
	OnlineConfAddr           string
	TimepadBaseURL           string
	TimepadToken             string
	TimepadTimeout           time.Duration
	TimepadV2BaseURL         string
	YooKassaBaseURL          string
	YooKassaShopID           string
	YooKassaSecretKey        string
	YooKassaTimeout          time.Duration
	YooKassaPollInterval     time.Duration
	YooKassaWebhookURL       string
	YooKassaReturnURL        string
	ConnectTimeout           time.Duration
	ShutdownTimeout          time.Duration
	LogDir                   string
	LogLevel                 slog.Level
}

type DatabaseConfig struct {
	URL string
}

type RedisConfig struct {
	Addr               string
	EventRepositoryTTL time.Duration
}

// Load использует правила чтения env монолита и собирает ошибки вместе.
func Load() (*Config, error) {

	var r envReader

	cfg := &Config{
		MetricsAddr:              r.str("METRICS_ADDR", "9091"),
		MetricsReadHeaderTimeout: r.positiveDuration("METRICS_READ_HEADER_TIMEOUT", 5*time.Second),
		GRPCPort:                 r.str("GRPC_PORT", "50051"),
		Database: DatabaseConfig{
			URL: r.required("DATABASE_URL"),
		},
		Redis: RedisConfig{
			Addr:               r.str("REDIS_ADDR", "localhost:6379"),
			EventRepositoryTTL: r.positiveDuration("EVENT_SEARCH_TTL", 48*time.Hour),
		},
		ProfileGRPCAddr:      r.str("PROFILE_GRPC_ADDR", "profile:50051"),
		ChatGRPCAddr:         r.str("CHAT_GRPC_ADDR", "chat:50051"),
		OnlineConfAddr:       r.str("ONLINECONF_GRPC_ADDR", "onlineconf:50051"),
		TimepadBaseURL:       r.str("TIMEPAD_BASE_URL", "https://api.timepad.ru/v1/events.json"),
		TimepadToken:         r.required("TIMEPAD_API_TOKEN"),
		TimepadTimeout:       r.positiveDuration("TIMEPAD_HTTP_CLIENT_TIMEOUT", 5*time.Second),
		TimepadV2BaseURL:     r.str("TIMEPAD_V2_BASE_URL", "https://ontp.timepad.ru/api"),
		YooKassaBaseURL:      r.str("YOOKASSA_BASE_URL", "https://api.yookassa.ru/v3"),
		YooKassaShopID:       r.required("YOOKASSA_SHOP_ID"),
		YooKassaSecretKey:    r.required("YOOKASSA_SECRET_KEY"),
		YooKassaTimeout:      r.positiveDuration("YOOKASSA_HTTP_CLIENT_TIMEOUT", 5*time.Second),
		YooKassaPollInterval: r.positiveDuration("YOOKASSA_POLL_INTERVAL", 15*time.Second),
		YooKassaWebhookURL:   r.str("YOOKASSA_WEBHOOK_URL", "https://totally-swipes.ru/api/v1/payments/webhook"),
		YooKassaReturnURL:    r.str("YOOKASSA_RETURN_URL", "https://totally-swipes.ru/feed"),
		ConnectTimeout:       r.positiveDuration("CONNECT_TIMEOUT", 5*time.Second),
		ShutdownTimeout:      r.positiveDuration("SHUTDOWN_TIMEOUT", 10*time.Second),
		LogDir:               r.str("LOG_DIR", "./logs/matching"),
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
