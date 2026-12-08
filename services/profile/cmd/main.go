// Сервис анкет: анкета, фото, психологический тест, фильтр поиска и геолокация по gRPC.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"dating-app/pkg/dbpool"
	"dating-app/pkg/onlineconf"
	"dating-app/pkg/telemetry"
	onlineconfpb "dating-app/services/onlineconf/api/gen/go/onlineconf/v1"
	profilepb "dating-app/services/profile/api/gen/go/profile/v1"

	"dating-app/services/profile/internal/client"
	"dating-app/services/profile/internal/config"
	delivery "dating-app/services/profile/internal/delivery/grpc"
	"dating-app/services/profile/internal/grpcclient"
	"dating-app/services/profile/internal/grpcserver"
	"dating-app/services/profile/internal/logging"
	"dating-app/services/profile/internal/provider/geocoder"
	"dating-app/services/profile/internal/psychotest"
	"dating-app/services/profile/internal/repository/postgres"
	redisrepo "dating-app/services/profile/internal/repository/redis"
	"dating-app/services/profile/internal/service"
	pgstorage "dating-app/services/profile/internal/storage/postgres"
	redisstorage "dating-app/services/profile/internal/storage/redis"
	"dating-app/services/profile/internal/storage/s3"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
)

const connectTimeout = 5 * time.Second

func main() {
	if err := start(); err != nil {
		os.Exit(1)
	}
}

func start() error {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config", "error", err)
		return err
	}

	logger, logFile, err := logging.NewWithLevel(cfg.LogDir, cfg.LogLevel)
	if err != nil {
		slog.Error("init logger", "error", err)
		return err
	}
	defer logFile.Close()
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, cfg, logger); err != nil {
		logger.Error("profile service stopped", "error", err)
		return err
	}
	return nil
}

func run(ctx context.Context, cfg *config.Config, logger *slog.Logger) error {

	metrics, err := telemetry.New(ctx, "profile")

	if err != nil {
		return err
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()

		if err := metrics.Shutdown(shutdownCtx); err != nil {
			slog.Warn("shutdown profile telemetry", "error", err)
		}
	}()

	otel.SetMeterProvider(metrics.Provider)
	otel.SetTracerProvider(metrics.TracerProvider)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	test, err := psychotest.Load()
	if err != nil {
		return err
	}

	connectCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()

	db, err := pgstorage.OpenPostgres(connectCtx, cfg.DatabaseURL, pgstorage.NewTracer(logger))
	if err != nil {
		return err
	}
	defer db.Close()

	// Лимиты пула согласованы с CONNECTION LIMIT роли profile_app (db/security/roles.sql).
	poolLimits, err := dbpool.Configure(db, 10)
	if err != nil {
		return fmt.Errorf("configure postgres pool: %w", err)
	}
	slog.Info("postgres pool configured", "max_open", poolLimits.MaxOpen, "max_idle", poolLimits.MaxIdle,
		"max_lifetime", poolLimits.MaxLifetime, "max_idle_time", poolLimits.MaxIdleTime)

	if err := metrics.RegisterDB(db, "postgres"); err != nil {
		return err
	}

	rdb, err := redisstorage.OpenRedis(connectCtx, cfg.RedisAddr)
	if err != nil {
		return err
	}
	defer rdb.Close()

	photoStorage, err := s3.OpenMinIOStorage(connectCtx, cfg.MinIO)
	if err != nil {
		return err
	}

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
		return err
	}
	defer onlineConfConn.Close()

	runtimeConfig := onlineconf.New(onlineconfpb.NewConfigReaderClient(onlineConfConn))

	profileRepo := postgres.NewProfileRepository(db)
	compatibilitySvc := service.NewCompatibilityService()
	// Фото отдаёт gateway (/media/...), порт MinIO снаружи закрыт.
	photoURLs := s3.NewProxyURLProvider(cfg.PublicURL)
	reverseGeocoder := geocoder.NewDaData(&http.Client{Timeout: cfg.Geocoder.HTTPClientTimeout}, cfg.Geocoder.BaseURL, cfg.Geocoder.APIKey)

	server := delivery.NewServer(
		service.NewProfileService(profileRepo, photoURLs, photoStorage, client.NewOnlineConf(runtimeConfig)),
		photoStorage,
		service.NewFilterService(postgres.NewFilterRepository(db)),
		service.NewPsychoTestService(postgres.NewPsychoTestRepository(db), profileRepo, compatibilitySvc, test),
		service.NewLocationService(
			postgres.NewLocationRepository(db),
			reverseGeocoder,
			redisrepo.NewLocationPreviewRepository(rdb, cfg.LocationPreviewTTL),
		),
	)

	srv := grpc.NewServer(
		grpc.StatsHandler(
			otelgrpc.NewServerHandler(
				otelgrpc.WithMeterProvider(metrics.Provider),
				otelgrpc.WithTracerProvider(metrics.TracerProvider),
			),
		),

		grpc.MaxRecvMsgSize(grpcserver.MaxMsgSize),
		grpc.MaxSendMsgSize(grpcserver.MaxMsgSize),
		grpc.ChainUnaryInterceptor(
			grpcserver.RecoveryInterceptor,
			grpcserver.RequestIDInterceptor,
			grpcserver.LoggingInterceptor,
			grpcserver.ErrorInterceptor,
		),
	)
	profilepb.RegisterProfileServiceServer(srv, server)

	healthServer := health.NewServer()
	healthpb.RegisterHealthServer(srv, healthServer)
	healthServer.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthServer.SetServingStatus(profilepb.ProfileService_ServiceDesc.ServiceName, healthpb.HealthCheckResponse_SERVING)
	defer healthServer.Shutdown()

	reflection.Register(srv)

	listener, err := net.Listen("tcp", ":"+cfg.GRPCPort)

	if err != nil {
		return fmt.Errorf("listen profile grpc: %w", err)
	}
	defer listener.Close()

	metricsRouter := http.NewServeMux()
	metricsRouter.Handle("/metrics", metrics.Handler)

	metricsServer := &http.Server{
		Addr:              ":" + cfg.MetricsAddr,
		Handler:           metricsRouter,
		ReadHeaderTimeout: cfg.MetricsReadHeaderTimeout,
	}

	slog.Info("profile grpc server started", "port", cfg.GRPCPort)

	return serveGRPC(ctx, srv, metricsServer, listener, cfg.ShutdownTimeout, healthServer.Shutdown)
}
