package main

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"dating-app/pkg/onlineconf"
	"dating-app/pkg/telemetry"
	chatpb "dating-app/services/chat/api/gen/go/chat/v1"
	matchpb "dating-app/services/matching/api/gen/go/match/v1"
	"dating-app/services/matching/internal/client"
	"dating-app/services/matching/internal/config"
	delivery "dating-app/services/matching/internal/delivery/grpc"
	"dating-app/services/matching/internal/grpcclient"
	"dating-app/services/matching/internal/grpcserver"
	"dating-app/services/matching/internal/logging"
	"dating-app/services/matching/internal/provider/timepad"
	"dating-app/services/matching/internal/provider/timepadv2"
	"dating-app/services/matching/internal/provider/yookassa"
	"dating-app/services/matching/internal/repository/postgres"
	redisrepo "dating-app/services/matching/internal/repository/redis"
	"dating-app/services/matching/internal/service"
	onlineconfpb "dating-app/services/onlineconf/api/gen/go/onlineconf/v1"
	profilepb "dating-app/services/profile/api/gen/go/profile/v1"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

// cityCacheTTL - сколько хранится соответствие города и его ID в Timepad
const cityCacheTTL = 365 * 24 * time.Hour

func main() {

	if err := start(); err != nil {
		os.Exit(1)
	}
}

func start() error {

	cfg, err := config.Load()

	if err != nil {
		slog.Error("load matching config", "error", err)
		return err
	}

	logger, logFile, err := logging.New(cfg.LogDir, cfg.LogLevel)

	if err != nil {
		slog.Error("init matching logger", "error", err)
		return fmt.Errorf("init logger: %w", err)
	}

	defer logFile.Close()
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, cfg); err != nil {
		logger.Error("matching stopped", "error", err)
		return err
	}

	return nil
}

func run(ctx context.Context, cfg *config.Config) error {

	metrics, err := telemetry.New(ctx, "matching")

	if err != nil {
		return err
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()

		if err := metrics.Shutdown(shutdownCtx); err != nil {
			slog.Warn("shutdown matching telemetry", "error", err)
		}
	}()

	otel.SetMeterProvider(metrics.Provider)
	otel.SetTracerProvider(metrics.TracerProvider)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	db, err := sql.Open("pgx", cfg.Database.URL)
	if err != nil {
		return fmt.Errorf("open postgres: %w", err)
	}
	defer db.Close()

	connectCtx, cancel := context.WithTimeout(ctx, cfg.ConnectTimeout)
	err = db.PingContext(connectCtx)
	cancel()

	if err != nil {
		return fmt.Errorf("connect postgres: %w", err)
	}

	redisClient := redis.NewClient(&redis.Options{Addr: cfg.Redis.Addr})
	defer redisClient.Close()
	connectCtx, cancel = context.WithTimeout(ctx, cfg.ConnectTimeout)
	err = redisClient.Ping(connectCtx).Err()
	cancel()

	if err != nil {
		return fmt.Errorf("connect redis: %w", err)
	}

	profileConn, err := grpc.NewClient(cfg.ProfileGRPCAddr,
		grpc.WithStatsHandler(otelgrpc.NewClientHandler(
			otelgrpc.WithTracerProvider(metrics.TracerProvider),
			otelgrpc.WithMeterProvider(metrics.Provider),
		)),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithChainUnaryInterceptor(
			grpcclient.RequestIDInterceptor,
		))

	if err != nil {
		return fmt.Errorf("create profile client: %w", err)
	}
	defer profileConn.Close()

	chatConn, err := grpc.NewClient(
		cfg.ChatGRPCAddr,
		grpc.WithStatsHandler(otelgrpc.NewClientHandler(
			otelgrpc.WithTracerProvider(metrics.TracerProvider),
			otelgrpc.WithMeterProvider(metrics.Provider),
		)),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)

	if err != nil {
		return fmt.Errorf("create chat client: %w", err)
	}
	defer chatConn.Close()

	onlineConfConn, err := grpc.NewClient(cfg.OnlineConfAddr,
		grpc.WithStatsHandler(otelgrpc.NewClientHandler(
			otelgrpc.WithTracerProvider(metrics.TracerProvider),
			otelgrpc.WithMeterProvider(metrics.Provider),
		)),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(onlineconf.MaxSnapshotSize)),
		grpc.WithChainUnaryInterceptor(
			grpcclient.RequestIDInterceptor,
		),
	)

	if err != nil {
		return fmt.Errorf("create onlineconf client: %w", err)
	}
	defer onlineConfConn.Close()

	runtimeConfig := onlineconf.New(onlineconfpb.NewConfigReaderClient(onlineConfConn))

	profiles := client.NewProfileAdapter(profilepb.NewProfileServiceClient(profileConn))
	chat := client.NewChatAdapter(chatpb.NewChatServiceClient(chatConn))
	timepadProvider := timepad.NewTimepadProvider(
		&http.Client{Timeout: cfg.TimepadTimeout},
		cfg.TimepadBaseURL,
		cfg.TimepadToken,
	)

	timepadV2Provider := timepadv2.NewProvider(
		&http.Client{Timeout: cfg.TimepadTimeout},
		cfg.TimepadV2BaseURL,
		redisrepo.NewCityRepository(redisClient, cityCacheTTL),
	)

	matchRepo := postgres.NewMatchRepository(db)
	swipeRepo := postgres.NewSwipeRepository(db)
	feedRepo := postgres.NewFeedRepository(db)
	eventRepo := redisrepo.NewEventRepository(redisClient, cfg.Redis.EventRepositoryTTL)
	superlikesRepo := postgres.NewSuperlikesRepository(db)
	paymentProvider := yookassa.NewPaymentProvider(
		&http.Client{Timeout: cfg.YooKassaTimeout},
		cfg.YooKassaBaseURL,
		cfg.YooKassaShopID,
		cfg.YooKassaSecretKey,
	)

	compatibility := service.NewCompatibilityService()
	matches := service.NewMatchService(matchRepo, profiles, compatibility, eventRepo)
	feed := service.NewFeedService(profiles, feedRepo, compatibility)
	swipes := service.NewSwipeService(swipeRepo, profiles, chat, chat)
	runtimeSettings := client.NewOnlineConfAdapter(runtimeConfig)
	events := service.NewEventService(timepadProvider, matchRepo, eventRepo, runtimeSettings).
		WithTimepadV2(timepadV2Provider, runtimeSettings)
	superlikes := service.NewSuperlikesService(superlikesRepo, paymentProvider, cfg.YooKassaReturnURL, chat)
	matchHandler := delivery.NewMatchHandler(matches, feed, swipes, events, superlikes)

	server := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler(
			otelgrpc.WithMeterProvider(metrics.Provider),
			otelgrpc.WithTracerProvider(metrics.TracerProvider),
		)),
		grpc.ChainUnaryInterceptor(
			grpcserver.RecoveryInterceptor,
			grpcserver.RequestIDInterceptor,
			grpcserver.LoggingInterceptor,
		),
	)
	matchpb.RegisterMatchServiceServer(server, matchHandler)
	healthServer := health.NewServer()
	healthpb.RegisterHealthServer(server, healthServer)
	healthServer.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthServer.SetServingStatus(matchpb.MatchService_ServiceDesc.ServiceName, healthpb.HealthCheckResponse_SERVING)
	defer healthServer.Shutdown()
	listener, err := net.Listen("tcp", ":"+cfg.GRPCPort)

	if err != nil {
		return fmt.Errorf("listen grpc: %w", err)
	}

	defer listener.Close()

	slog.Info("matching grpc started", "port", cfg.GRPCPort)

	metricsRouter := http.NewServeMux()
	metricsRouter.Handle("/metrics", metrics.Handler)
	metricsServer := &http.Server{
		Addr:              ":" + cfg.MetricsAddr,
		Handler:           metricsRouter,
		ReadHeaderTimeout: cfg.MetricsReadHeaderTimeout,
	}

	pollCtx, stopPolling := context.WithCancel(ctx)
	pollingDone := make(chan struct{})

	go func() {
		defer close(pollingDone)
		superlikes.RunPaymentPolling(pollCtx, cfg.YooKassaPollInterval)
	}()

	// Дожидаемся опроса до закрытия соединений с PostgreSQL и Chat.
	defer func() {
		stopPolling()
		<-pollingDone
	}()

	return serveGRPC(ctx, server, metricsServer, listener, cfg.ShutdownTimeout, healthServer.Shutdown)
}
