package config_test

import (
	"dating-app/services/matching/internal/config"
	"strings"
	"testing"
	"time"
)

func TestConfig(t *testing.T) {
	setYooKassaCredentials(t)

	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("TIMEPAD_API_TOKEN", "test-token")
	t.Setenv("GRPC_PORT", "50051")
	t.Setenv("EVENT_SEARCH_TTL", "48h")
	t.Setenv("CHAT_GRPC_ADDR", "")
	cfg, err := config.Load()

	if err != nil || cfg.GRPCPort != "50051" || cfg.Redis.EventRepositoryTTL != 48*time.Hour || cfg.ChatGRPCAddr != "chat:50051" {
		t.Fatalf("config = %v, error = %v", cfg, err)
	}

	for _, key := range []string{"GRPC_PORT", "EVENT_SEARCH_TTL", "LOG_LEVEL"} {
		t.Run(key, func(t *testing.T) {

			t.Setenv(key, "invalid")

			if _, err := config.Load(); err == nil {
				t.Fatal("expected config error")
			}
		})
	}
}

func TestConnectionFields(t *testing.T) {
	setYooKassaCredentials(t)
	t.Setenv("DATABASE_URL", "postgres://matching_app@localhost/matching")
	t.Setenv("TIMEPAD_API_TOKEN", "token")
	t.Setenv("REDIS_ADDR", "redis:6379")
	t.Setenv("EVENT_SEARCH_TTL", "24h")
	t.Setenv("CHAT_GRPC_ADDR", "chat-instance:50052")

	cfg, err := config.Load()

	if err != nil || cfg.Database.URL != "postgres://matching_app@localhost/matching" || cfg.Redis.Addr != "redis:6379" || cfg.Redis.EventRepositoryTTL != 24*time.Hour || cfg.ChatGRPCAddr != "chat-instance:50052" {
		t.Fatalf("config = %#v, error = %v", cfg, err)
	}
}

func TestPositiveDurations(t *testing.T) {
	setYooKassaCredentials(t)
	t.Setenv("DATABASE_URL", "postgres://localhost/matching")
	t.Setenv("TIMEPAD_API_TOKEN", "token")

	for _, value := range []string{"0s", "-1s", "invalid"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("EVENT_SEARCH_TTL", value)

			if cfg, err := config.Load(); err == nil || cfg != nil {
				t.Fatalf("config = %#v, error = %v", cfg, err)
			}
		})
	}
}

func TestMissingEnvironmentAggregatesErrors(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("TIMEPAD_API_TOKEN", "")
	t.Setenv("YOOKASSA_SHOP_ID", "")
	t.Setenv("YOOKASSA_SECRET_KEY", "")

	cfg, err := config.Load()

	if cfg != nil || err == nil || !strings.Contains(err.Error(), "DATABASE_URL") || !strings.Contains(err.Error(), "TIMEPAD_API_TOKEN") ||
		!strings.Contains(err.Error(), "YOOKASSA_SHOP_ID") || !strings.Contains(err.Error(), "YOOKASSA_SECRET_KEY") {
		t.Fatalf("config = %#v, error = %v", cfg, err)
	}
}

func setYooKassaCredentials(t *testing.T) {

	t.Helper()
	t.Setenv("YOOKASSA_SHOP_ID", "test-shop")
	t.Setenv("YOOKASSA_SECRET_KEY", "test-secret")
}

func TestYooKassaConfig(t *testing.T) {

	setYooKassaCredentials(t)
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("TIMEPAD_API_TOKEN", "test-token")

	for _, key := range []string{"YOOKASSA_BASE_URL", "YOOKASSA_HTTP_CLIENT_TIMEOUT", "YOOKASSA_POLL_INTERVAL", "YOOKASSA_WEBHOOK_URL", "YOOKASSA_RETURN_URL"} {
		t.Setenv(key, "")
	}

	cfg, err := config.Load()

	if err != nil {
		t.Fatal(err)
	}

	if cfg.YooKassaShopID != "test-shop" || cfg.YooKassaSecretKey != "test-secret" ||
		cfg.YooKassaBaseURL != "https://api.yookassa.ru/v3" || cfg.YooKassaTimeout != 5*time.Second ||
		cfg.YooKassaPollInterval != 15*time.Second ||
		cfg.YooKassaWebhookURL != "https://totally-swipes.ru/api/v1/payments/webhook" ||
		cfg.YooKassaReturnURL != "https://totally-swipes.ru/feed" {
		t.Fatal("unexpected YooKassa defaults")
	}

	t.Setenv("YOOKASSA_BASE_URL", "https://payments.example/v3")
	t.Setenv("YOOKASSA_HTTP_CLIENT_TIMEOUT", "8s")
	t.Setenv("YOOKASSA_POLL_INTERVAL", "40s")
	t.Setenv("YOOKASSA_WEBHOOK_URL", "https://app.example/webhook")
	t.Setenv("YOOKASSA_RETURN_URL", "https://app.example/return")
	cfg, err = config.Load()

	if err != nil || cfg.YooKassaTimeout != 8*time.Second || cfg.YooKassaPollInterval != 40*time.Second ||
		cfg.YooKassaBaseURL != "https://payments.example/v3" ||
		cfg.YooKassaWebhookURL != "https://app.example/webhook" || cfg.YooKassaReturnURL != "https://app.example/return" {
		t.Fatalf("YooKassa overrides not applied: %v", err)
	}

	for _, value := range []string{"0s", "-1s", "invalid"} {

		t.Run(value, func(t *testing.T) {

			t.Setenv("YOOKASSA_HTTP_CLIENT_TIMEOUT", value)

			if _, err := config.Load(); err == nil {
				t.Fatal("invalid YooKassa timeout accepted")
			}
		})
	}
}
