// Package config читает настройки сервиса анкет из окружения (см. services/profile/.env.example).
package config

import (
	"log/slog"
	"time"
)

type Config struct {
	MetricsAddr              string
	MetricsReadHeaderTimeout time.Duration
	GRPCPort                 string
	DatabaseURL              string
	RedisAddr                string
	PublicURL                string
	OnlineConfAddr           string
	LogDir                   string
	LogLevel                 slog.Level
	ShutdownTimeout          time.Duration

	LocationPreviewTTL time.Duration
	MinIO              MinIOConfig
	Geocoder           GeocoderConfig
	PhotoModeration    PhotoModerationConfig
}

type PhotoModerationConfig struct {
	Endpoint          string
	HTTPClientTimeout time.Duration
}

// MinIOConfig - подключение к хранилищу фото.
type MinIOConfig struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	UseTLS    bool
}

// GeocoderConfig - обратный геокодер DaData.
type GeocoderConfig struct {
	HTTPClientTimeout time.Duration
	BaseURL           string
	APIKey            string
}

func Load() (*Config, error) {
	var r Reader

	cfg := &Config{
		MetricsAddr:              r.Port("METRICS_ADDR", "9091"),
		MetricsReadHeaderTimeout: r.PositiveDuration("METRICS_READ_HEADER_TIMEOUT", 5*time.Second),
		GRPCPort:                 r.Port("GRPC_PORT", "50051"),
		DatabaseURL:              r.Required("DATABASE_URL"),
		RedisAddr:                r.Str("REDIS_ADDR", "localhost:6379"),
		PublicURL:                r.Required("PUBLIC_URL"),
		OnlineConfAddr:           r.Str("ONLINECONF_GRPC_ADDR", "onlineconf:50051"),
		LogDir:                   r.Str("LOG_DIR", "./logs/profile"),
		LogLevel:                 r.LogLevel("LOG_LEVEL", slog.LevelInfo),
		ShutdownTimeout:          r.PositiveDuration("SHUTDOWN_TIMEOUT", 10*time.Second),

		LocationPreviewTTL: r.PositiveDuration("LOCATION_PREVIEW_TTL", 10*time.Minute),
		PhotoModeration: PhotoModerationConfig{
			Endpoint:          r.Str("PHOTO_MODERATION_URL", "http://photo-moderator:8080/analyze"),
			HTTPClientTimeout: r.PositiveDuration("PHOTO_MODERATION_HTTP_CLIENT_TIMEOUT", 5*time.Second),
		},
		MinIO: MinIOConfig{
			Endpoint:  r.Str("MINIO_ENDPOINT", "minio:9000"),
			AccessKey: r.Required("MINIO_ACCESS_KEY"),
			SecretKey: r.Required("MINIO_SECRET_KEY"),
			Bucket:    r.Str("MINIO_BUCKET", "photos"),
			UseTLS:    r.Bool("MINIO_USE_TLS", false),
		},
		Geocoder: GeocoderConfig{
			HTTPClientTimeout: r.PositiveDuration("GEOCODER_HTTP_CLIENT_TIMEOUT", 5*time.Second),
			BaseURL:           r.Str("GEOCODER_BASE_URL", "https://suggestions.dadata.ru/suggestions/api/4_1/rs/geolocate/address"),
			APIKey:            r.Required("GEOCODER_API_KEY"),
		},
	}

	if err := r.Err(); err != nil {
		return nil, err
	}
	return cfg, nil
}
