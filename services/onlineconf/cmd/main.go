// Сервис OnlineConf: конфиги и feature flags для сервисов (ConfigReader) и админки (ConfigAdmin).
package main

import (
	"context"
	"database/sql"
	"dating-app/pkg/telemetry"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"dating-app/pkg/dbpool"
	pb "dating-app/services/onlineconf/api/gen/go/onlineconf/v1"
	"dating-app/services/onlineconf/internal/config"
	delivery "dating-app/services/onlineconf/internal/delivery/grpc"
	"dating-app/services/onlineconf/internal/grpcserver"
	"dating-app/services/onlineconf/internal/logging"
	"dating-app/services/onlineconf/internal/repository/postgres"
	redisrepo "dating-app/services/onlineconf/internal/repository/redis"
	"dating-app/services/onlineconf/internal/service"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func main() {

	if err := start(); err != nil {
		os.Exit(1)
	}
}

func start() error {

	cfg, err := config.Load()

	if err != nil {
		slog.Error("load onlineconf config", "error", err)
		return err
	}

	logger, logFile, err := logging.New(cfg.LogDir, cfg.LogLevel)

	if err != nil {
		slog.Error("init onlineconf logger", "error", err)
		return fmt.Errorf("init logger: %w", err)
	}

	defer logFile.Close()

	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)

	defer stop()

	if err := run(ctx, cfg); err != nil {
		logger.Error("onlineconf stopped", "error", err)
		return err
	}

	return nil
}

func run(ctx context.Context, cfg *config.Config) error {

	metrics, err := telemetry.New(ctx, "onlineconf")

	if err != nil {
		return err
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()

		if err := metrics.Shutdown(shutdownCtx); err != nil {
			slog.Warn("shutdown onlineconf telemetry", "error", err)
		}
	}()

	otel.SetMeterProvider(metrics.Provider)
	otel.SetTracerProvider(metrics.TracerProvider)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	db, err := sql.Open("pgx", cfg.DatabaseURL)

	if err != nil {
		return fmt.Errorf("open postgres: %w", err)
	}

	defer db.Close()

	// Лимиты пула согласованы с CONNECTION LIMIT роли onlineconf_app (db/security/roles.sql).
	poolLimits, err := dbpool.Configure(db, 5)
	if err != nil {
		return fmt.Errorf("configure postgres pool: %w", err)
	}
	slog.Info("postgres pool configured", "max_open", poolLimits.MaxOpen, "max_idle", poolLimits.MaxIdle,
		"max_lifetime", poolLimits.MaxLifetime, "max_idle_time", poolLimits.MaxIdleTime)

	connectCtx, cancel := context.WithTimeout(ctx, cfg.ConnectTimeout)
	err = db.PingContext(connectCtx)
	cancel()

	if err != nil {
		return fmt.Errorf("connect postgres: %w", err)
	}

	rdb := redis.NewClient(&redis.Options{
		Addr: cfg.RedisAddr, DialTimeout: 500 * time.Millisecond,
		ReadTimeout: 500 * time.Millisecond, WriteTimeout: 500 * time.Millisecond,
		MaxRetries: -1, ContextTimeoutEnabled: true,
	})
	defer rdb.Close()

	repo := postgres.NewConfigRepository(db)
	snapshots := redisrepo.NewSnapshotRepository(rdb, repo)
	handler := delivery.NewConfigHandler(service.New(repo, snapshots))

	// ErrorInterceptor не нужен: delivery сам переводит ошибки в статусы домена onlineconf
	server := grpc.NewServer(
		grpc.StatsHandler(otelgrpc.NewServerHandler(
			otelgrpc.WithTracerProvider(metrics.TracerProvider),
			otelgrpc.WithMeterProvider(metrics.Provider),
		)),
		grpc.ChainUnaryInterceptor(
			grpcserver.RecoveryInterceptor,
			grpcserver.RequestIDInterceptor,
			grpcserver.LoggingInterceptor,
		),
	)
	pb.RegisterConfigReaderServer(server, handler)
	pb.RegisterConfigAdminServer(server, handler)

	healthServer := health.NewServer()
	healthpb.RegisterHealthServer(server, healthServer)
	healthServer.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthServer.SetServingStatus(pb.ConfigReader_ServiceDesc.ServiceName, healthpb.HealthCheckResponse_SERVING)
	healthServer.SetServingStatus(pb.ConfigAdmin_ServiceDesc.ServiceName, healthpb.HealthCheckResponse_SERVING)

	defer healthServer.Shutdown()

	listener, err := net.Listen("tcp", ":"+cfg.GRPCPort)

	if err != nil {
		return fmt.Errorf("listen grpc: %w", err)
	}

	defer listener.Close()

	slog.Info("onlineconf grpc started", "port", cfg.GRPCPort)
	return delivery.ServeGRPC(ctx, server, listener, cfg.ShutdownTimeout, healthServer.Shutdown)
}
