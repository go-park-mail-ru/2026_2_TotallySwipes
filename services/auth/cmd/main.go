// Сервис авторизации: регистрация, вход, обновление и отзыв сессий по gRPC.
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
	"dating-app/pkg/telemetry"
	authpb "dating-app/services/auth/api/gen/go/auth/v1"
	"dating-app/services/auth/internal/auth"
	"dating-app/services/auth/internal/client"
	"dating-app/services/auth/internal/config"
	delivery "dating-app/services/auth/internal/delivery/grpc"
	"dating-app/services/auth/internal/grpcclient"
	"dating-app/services/auth/internal/grpcserver"
	"dating-app/services/auth/internal/logging"
	"dating-app/services/auth/internal/repository/postgres"
	redisrepo "dating-app/services/auth/internal/repository/redis"
	"dating-app/services/auth/internal/service"
	pgstorage "dating-app/services/auth/internal/storage/postgres"
	redisstorage "dating-app/services/auth/internal/storage/redis"
	profilepb "dating-app/services/profile/api/gen/go/profile/v1"

	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"google.golang.org/grpc"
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
		logger.Error("auth service stopped", "error", err)
		return err
	}
	return nil
}

func run(ctx context.Context, cfg *config.Config, logger *slog.Logger) error {

	metrics, err := telemetry.New(ctx, "auth")

	if err != nil {
		return err
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()

		if err := metrics.Shutdown(shutdownCtx); err != nil {
			slog.Warn("shutdown auth telemetry", "error", err)
		}
	}()

	otel.SetMeterProvider(metrics.Provider)
	otel.SetTracerProvider(metrics.TracerProvider)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	connectCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()

	db, err := pgstorage.OpenPostgres(connectCtx, cfg.DatabaseURL, pgstorage.NewTracer(logger))
	if err != nil {
		return err
	}
	defer db.Close()

	// Лимиты пула согласованы с CONNECTION LIMIT роли auth_app (db/security/roles.sql).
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

	profileConn, err := grpcclient.Dial(cfg.ProfileGRPCAddr, cfg.GRPCRequestTimeout,
		grpc.WithStatsHandler(otelgrpc.NewClientHandler(
			otelgrpc.WithTracerProvider(metrics.TracerProvider),
			otelgrpc.WithMeterProvider(metrics.Provider),
		)),
	)
	if err != nil {
		return err
	}
	defer profileConn.Close()

	authSvc := service.NewAuthService(
		postgres.NewUserRepository(db),
		client.NewProfileMissing(profilepb.NewProfileServiceClient(profileConn)),
		redisrepo.NewSessionRepository(rdb),
		auth.BcryptHasher{},
		auth.NewJWTIssuer(cfg.JWTSecret, cfg.JWTAccessTTL),
		cfg.JWTRefreshTTL,
	)

	srv := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler(
			otelgrpc.WithMeterProvider(metrics.Provider),
			otelgrpc.WithTracerProvider(metrics.TracerProvider),
		)),

		grpc.ChainUnaryInterceptor(
			grpcserver.RecoveryInterceptor,
			grpcserver.RequestIDInterceptor,
			grpcserver.LoggingInterceptor,
			grpcserver.ErrorInterceptor,
		),
	)
	authpb.RegisterAuthServiceServer(srv, delivery.NewServer(authSvc))

	healthServer := health.NewServer()
	healthpb.RegisterHealthServer(srv, healthServer)
	healthServer.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthServer.SetServingStatus(authpb.AuthService_ServiceDesc.ServiceName, healthpb.HealthCheckResponse_SERVING)
	defer healthServer.Shutdown()

	reflection.Register(srv)

	listener, err := net.Listen("tcp", ":"+cfg.GRPCPort)

	if err != nil {
		return fmt.Errorf("listen auth grpc: %w", err)
	}
	defer listener.Close()

	metricsRouter := http.NewServeMux()
	metricsRouter.Handle("/metrics", metrics.Handler)

	metricsServer := &http.Server{
		Addr:              ":" + cfg.MetricsAddr,
		Handler:           metricsRouter,
		ReadHeaderTimeout: cfg.MetricsReadHeaderTimeout,
	}

	slog.Info("auth grpc server started", "port", cfg.GRPCPort)

	return serveGRPC(ctx, srv, metricsServer, listener, cfg.ShutdownTimeout, healthServer.Shutdown)
}
