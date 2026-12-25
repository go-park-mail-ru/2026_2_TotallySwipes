package main

import (
	"context"
	"dating-app/pkg/onlineconf"
	"dating-app/pkg/telemetry"
	authpb "dating-app/services/auth/api/gen/go/auth/v1"
	chatpb "dating-app/services/chat/api/gen/go/chat/v1"
	"dating-app/services/gateway/internal/auth"
	"dating-app/services/gateway/internal/client"
	"dating-app/services/gateway/internal/config"
	"dating-app/services/gateway/internal/grpcclient"
	"dating-app/services/gateway/internal/handler"
	"dating-app/services/gateway/internal/logging"
	"dating-app/services/gateway/internal/middleware"
	"dating-app/services/gateway/internal/port"
	matchpb "dating-app/services/matching/api/gen/go/match/v1"
	onlineconfpb "dating-app/services/onlineconf/api/gen/go/onlineconf/v1"
	profilepb "dating-app/services/profile/api/gen/go/profile/v1"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/gorilla/mux"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type handlers struct {
	auth           *handler.AuthHandler
	feed           *handler.FeedHandler
	filter         *handler.FilterHandler
	match          *handler.MatchHandler
	profile        *handler.ProfileHandler
	psychoTest     *handler.PsychoTestHandler
	swipe          *handler.SwipeHandler
	location       *handler.LocationHandler
	event          *handler.EventHandler
	photo          *handler.PhotoHandler
	chat           *handler.ChatHTTPHandler
	report         *handler.ReportHandler
	paymentWebhook *handler.PaymentWebhookHandler
	superlikes     *handler.SuperlikesHandler
	ws             *handler.WSHandler
	config         *handler.ClientConfigHandler
	onlineConf     *handler.OnlineConfHandler
	admins         middleware.AdminChecker
	access         port.AccessChecker
}

const maxChatGRPCMessageSize = 12 << 20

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

	logger, logFile, err := logging.New(cfg.LogDir)
	if err != nil {
		slog.Error("init logger", "error", err)
		return err
	}
	defer logFile.Close()

	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, cfg); err != nil {
		logger.Error("server stopped", "error", err)
		return err
	}

	return nil
}

func run(ctx context.Context, cfg *config.Config) error {

	metrics, err := telemetry.New(ctx, "gateway")

	if err != nil {
		return err
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()

		if err := metrics.Shutdown(shutdownCtx); err != nil {
			slog.Warn("shutdown gateway telemetry", "error", err)
		}
	}()

	otel.SetMeterProvider(metrics.Provider)
	otel.SetTracerProvider(metrics.TracerProvider)
	otel.SetTextMapPropagator(propagation.TraceContext{})

	authConn, err := grpc.NewClient(
		cfg.GRPC.AuthAddr,
		grpc.WithStatsHandler(otelgrpc.NewClientHandler(
			otelgrpc.WithTracerProvider(metrics.TracerProvider),
			otelgrpc.WithMeterProvider(metrics.Provider),
		)),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.MaxCallSendMsgSize(grpcclient.MaxMsgSize), grpc.MaxCallRecvMsgSize(grpcclient.MaxMsgSize)),
		grpc.WithChainUnaryInterceptor(
			grpcclient.UnaryInterceptor(0),
			grpcclient.UnaryTimeoutInterceptor(cfg.GRPC.RequestTimeout),
		),
	)

	if err != nil {
		return fmt.Errorf("create auth client: %w", err)
	}
	defer authConn.Close()

	authClient := authpb.NewAuthServiceClient(authConn)
	authAdapter := client.NewAuthAdapter(authClient)
	authHandler := handler.NewAuthHandler(authAdapter, cfg.Auth.CookieSecure)

	profileConn, err := grpc.NewClient(
		cfg.GRPC.ProfileAddr,
		grpc.WithStatsHandler(otelgrpc.NewClientHandler(
			otelgrpc.WithTracerProvider(metrics.TracerProvider),
			otelgrpc.WithMeterProvider(metrics.Provider),
		)),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.MaxCallSendMsgSize(grpcclient.MaxMsgSize), grpc.MaxCallRecvMsgSize(grpcclient.MaxMsgSize)),
		grpc.WithChainUnaryInterceptor(
			grpcclient.UnaryInterceptor(0),
			grpcclient.UnaryTimeoutInterceptor(cfg.GRPC.RequestTimeout),
		),
	)

	if err != nil {
		return fmt.Errorf("create profile client: %w", err)
	}
	defer profileConn.Close()

	onlineConfConn, err := grpc.NewClient(
		cfg.GRPC.OnlineConfAddr,
		grpc.WithStatsHandler(otelgrpc.NewClientHandler(
			otelgrpc.WithTracerProvider(metrics.TracerProvider),
			otelgrpc.WithMeterProvider(metrics.Provider),
		)),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.MaxCallRecvMsgSize(onlineconf.MaxSnapshotSize)),
		grpc.WithChainUnaryInterceptor(
			grpcclient.UnaryInterceptor(0),
			grpcclient.UnaryTimeoutInterceptor(cfg.GRPC.RequestTimeout),
		),
	)

	if err != nil {
		return fmt.Errorf("create onlineconf client: %w", err)
	}
	defer onlineConfConn.Close()

	runtimeConfig := onlineconf.New(onlineconfpb.NewConfigReaderClient(onlineConfConn))
	runtimeSettings := client.NewRuntimeSettings(runtimeConfig)
	onlineConfAdapter := client.NewOnlineConfAdapter(onlineconfpb.NewConfigAdminClient(onlineConfConn))

	profileClient := profilepb.NewProfileServiceClient(profileConn)
	profileAdapter := client.NewProfileAdapter(profileClient)
	photoAdapter := client.NewPhotoAdapter(profileClient)
	psychoAdapter := client.NewPsychoTestAdapter(profileClient)
	filterAdapter := client.NewFilterAdapter(profileClient)
	locationAdapter := client.NewLocationAdapter(profileClient)

	profileHandler := handler.NewProfileHandler(profileAdapter, runtimeSettings)
	photoHandler := handler.NewPhotoHandler(photoAdapter)
	psychoHandler := handler.NewPsychoTestHandler(psychoAdapter)
	filterHandler := handler.NewFilterHandler(filterAdapter)
	locationHandler := handler.NewLocationHandler(locationAdapter)

	matchConn, err := grpc.NewClient(
		cfg.GRPC.MatchingAddr,
		grpc.WithStatsHandler(otelgrpc.NewClientHandler(
			otelgrpc.WithTracerProvider(metrics.TracerProvider),
			otelgrpc.WithMeterProvider(metrics.Provider),
		)),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.MaxCallSendMsgSize(grpcclient.MaxMsgSize), grpc.MaxCallRecvMsgSize(grpcclient.MaxMsgSize)),
		grpc.WithChainUnaryInterceptor(
			grpcclient.UnaryInterceptor(0),
			grpcclient.UnaryTimeoutInterceptor(cfg.GRPC.RequestTimeout),
		),
	)

	if err != nil {
		return fmt.Errorf("create matching client: %w", err)
	}
	defer matchConn.Close()

	matchClient := matchpb.NewMatchServiceClient(matchConn)
	matchAdapter := client.NewMatchAdapter(matchClient)
	eventAdapter := client.NewEventAdapter(matchClient)
	swipeAdapter := client.NewSwipeAdapter(matchClient)
	feedAdapter := client.NewFeedAdapter(matchClient)
	superlikesAdapter := client.NewSuperlikesAdapter(matchClient)

	matchHandler := handler.NewMatchHandler(matchAdapter)
	eventHandler := handler.NewEventHandler(eventAdapter)
	swipeHandler := handler.NewSwipeHandler(swipeAdapter)
	feedHandler := handler.NewFeedHandler(feedAdapter)

	chatConn, err := grpc.NewClient(
		cfg.GRPC.ChatAddr,
		grpc.WithStatsHandler(otelgrpc.NewClientHandler(
			otelgrpc.WithTracerProvider(metrics.TracerProvider),
			otelgrpc.WithMeterProvider(metrics.Provider),
		)),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(
			grpc.MaxCallSendMsgSize(maxChatGRPCMessageSize),
			grpc.MaxCallRecvMsgSize(grpcclient.MaxMsgSize),
		),
		grpc.WithChainUnaryInterceptor(
			grpcclient.UnaryInterceptor(0),
			grpcclient.UnaryTimeoutInterceptor(cfg.GRPC.RequestTimeout),
		),
		grpc.WithChainStreamInterceptor(
			grpcclient.StreamRequestIDInterceptor,
		),
	)

	if err != nil {
		return fmt.Errorf("create chat client: %w", err)
	}
	defer chatConn.Close()

	chatClient := chatpb.NewChatServiceClient(chatConn)
	chatAdapter := client.NewChatAdapter(chatClient)
	chatHandler := handler.NewChatHandler(chatAdapter)
	reportAdapter := client.NewReportAdapter(chatClient)
	reportHandler := handler.NewReportHandler(reportAdapter)
	wsHandler := handler.NewWSHandler(cfg.WebSocket, chatAdapter, authAdapter)

	h := handlers{
		auth:           authHandler,
		feed:           feedHandler,
		filter:         filterHandler,
		match:          matchHandler,
		profile:        profileHandler,
		psychoTest:     psychoHandler,
		swipe:          swipeHandler,
		location:       locationHandler,
		event:          eventHandler,
		photo:          photoHandler,
		chat:           chatHandler,
		report:         reportHandler,
		paymentWebhook: handler.NewPaymentWebhookHandler(superlikesAdapter),
		superlikes:     handler.NewSuperlikesHandler(superlikesAdapter),
		ws:             wsHandler,
		config:         handler.NewClientConfigHandler(runtimeSettings),
		onlineConf:     handler.NewOnlineConfHandler(onlineConfAdapter),
		admins:         onlineConfAdapter,
		access:         authAdapter,
	}

	metricsRouter := http.NewServeMux()
	metricsRouter.Handle("/metrics", metrics.Handler)
	metricsServer := &http.Server{
		Addr:              ":" + cfg.MetricsAddr,
		Handler:           metricsRouter,
		ReadHeaderTimeout: cfg.MetricsReadHeaderTimeout,
	}

	issuer := auth.NewJWTIssuer(cfg.Auth.JWTSecret, cfg.Auth.JWTAccessTTL)

	router := newRouter(cfg, issuer, h)

	metricsMiddleware, err := middleware.NewMetrics(router, metrics.Provider)

	if err != nil {
		return err
	}

	var root http.Handler = router
	root = middleware.CSRF(root)
	root = middleware.CORS(cfg.HTTP.CORSOrigins)(root)
	root = middleware.Logging(root)
	root = middleware.RequestID(root)
	root = middleware.Recovery(root)
	root = metricsMiddleware(root)
	root = middleware.Tracing(router, metrics.TracerProvider)(root)
	srv := &http.Server{
		Addr:              ":" + cfg.HTTP.Port,
		Handler:           root,
		ReadHeaderTimeout: cfg.HTTP.ReadHeaderTimeout,
		ReadTimeout:       cfg.HTTP.ReadTimeout,
		WriteTimeout:      cfg.HTTP.WriteTimeout,
		IdleTimeout:       cfg.HTTP.IdleTimeout,
	}

	listener, err := net.Listen("tcp", srv.Addr)

	if err != nil {
		return fmt.Errorf("listen gateway http: %w", err)
	}

	defer listener.Close()
	slog.Info("starting server", "port", cfg.HTTP.Port)

	return serveHTTP(ctx, srv, metricsServer, listener, wsHandler, cfg)
}

func newRouter(cfg *config.Config, issuer *auth.JWTIssuer, h handlers) *mux.Router {
	r := mux.NewRouter()
	r.HandleFunc("/health", handler.GetHealth).Methods(http.MethodGet)

	// files := http.FileServer(http.Dir(cfg.PhotoDir))
	// r.PathPrefix("/cats/").Handler(http.StripPrefix("/cats/", files)).Methods(http.MethodGet, http.MethodHead)
	r.HandleFunc(handler.PhotoRoutePrefix+"{key:.+}", h.photo.Get).Methods(http.MethodGet, http.MethodHead)

	api := r.PathPrefix("/api/v1").Subrouter()
	api.HandleFunc("/payments/webhook", h.paymentWebhook.Handle).Methods(http.MethodPost)
	requireAuth := middleware.Auth(issuer, h.access)
	r.Handle("/ws", requireAuth(h.ws)).Methods(http.MethodGet)

	authed := func(fn handler.UserHandlerFunc) http.Handler { return requireAuth(handler.WithUser(fn)) }

	authRouter := api.PathPrefix("/auth").Subrouter()
	authRouter.HandleFunc("/register", h.auth.Register).Methods(http.MethodPost)
	authRouter.HandleFunc("/login", h.auth.Login).Methods(http.MethodPost)
	authRouter.HandleFunc("/logout", h.auth.Logout).Methods(http.MethodPost)
	authRouter.HandleFunc("/refresh", h.auth.Refresh).Methods(http.MethodPost)
	authRouter.HandleFunc("/csrf", h.auth.CSRF).Methods(http.MethodGet)

	api.Handle("/feed", authed(h.feed.Get)).Methods(http.MethodGet)
	api.Handle("/feed/swipe", requireAuth(middleware.RequireIdempotencyKey(handler.WithUser(h.swipe.Swipe)))).Methods(http.MethodPost)
	api.Handle("/report", authed(h.report.Create)).Methods(http.MethodPost)
	api.Handle("/superlikes/me", authed(h.superlikes.GetBalance)).Methods(http.MethodGet)
	api.Handle("/superlikes/price", authed(h.superlikes.GetPrice)).Methods(http.MethodGet)
	api.Handle("/superlikes/payments", requireAuth(middleware.RequireIdempotencyKey(handler.WithUser(h.superlikes.CreatePayment)))).Methods(http.MethodPost)
	api.Handle("/superlikes/payments/{payment_id}", authed(h.superlikes.GetPayment)).Methods(http.MethodGet)

	api.Handle("/matches", authed(h.match.List)).Methods(http.MethodGet)
	api.Handle("/matches/summary", authed(h.match.Summary)).Methods(http.MethodGet)
	api.Handle("/matches/{match_id}/meetup-availability", authed(h.match.GetMeetupAvailability)).Methods(http.MethodGet)
	api.Handle("/matches/{match_id}/seen", authed(h.match.MarkSeen)).Methods(http.MethodPost)

	api.Handle("/chats", authed(h.chat.List)).Methods(http.MethodGet)
	api.Handle("/chats/summary", authed(h.chat.Summary)).Methods(http.MethodGet)
	api.Handle("/chats/{chat_id}", authed(h.chat.Get)).Methods(http.MethodGet)
	api.Handle("/chats/{chat_id}/seen", authed(h.chat.MarkSeen)).Methods(http.MethodPost)
	api.Handle("/chats/{chat_id}/messages", authed(h.chat.GetMessages)).Methods(http.MethodGet)
	api.Handle("/chats/{chat_id}/messages/{message_id}/media", authed(h.chat.GetMedia)).Methods(http.MethodGet)
	api.Handle("/chats/{chat_id}/messages/media", authed(h.chat.SendMedia)).Methods(http.MethodPost)

	api.Handle("/filters/me", authed(h.filter.Get)).Methods(http.MethodGet)
	api.Handle("/filters/me", authed(h.filter.Set)).Methods(http.MethodPut)

	api.Handle("/profile/me", authed(h.profile.Get)).Methods(http.MethodGet)
	api.Handle("/profile/me", authed(h.profile.Update)).Methods(http.MethodPatch)
	api.Handle("/profile/me/short", authed(h.profile.ShortProfile)).Methods(http.MethodGet)
	api.Handle("/profile/me/photos", authed(h.profile.AddPhoto)).Methods(http.MethodPost)
	api.Handle("/profile/me/photos/order", authed(h.profile.ReorderPhotos)).Methods(http.MethodPut)
	api.Handle("/profile/me/photos/{photo_id}", authed(h.profile.DeletePhoto)).Methods(http.MethodDelete)
	api.Handle("/profiles/{user_id}", authed(h.match.GetMatchedProfile)).Methods(http.MethodGet)

	api.Handle("/tests/current", authed(h.psychoTest.Current)).Methods(http.MethodGet)
	api.Handle("/tests/results/me", authed(h.psychoTest.MyResult)).Methods(http.MethodGet)
	api.Handle("/tests/{test_id}/results", authed(h.psychoTest.Submit)).Methods(http.MethodPost)

	api.Handle("/location/me/preview", authed(h.location.Preview)).Methods(http.MethodPost)
	api.Handle("/location/me", authed(h.location.SaveLocation)).Methods(http.MethodPut)
	api.Handle("/location/me", authed(h.location.GetLocation)).Methods(http.MethodGet)
	api.Handle("/matches/{match_id}/search-places", authed(h.event.CreateSearch)).Methods(http.MethodPost)
	api.Handle("/matches/{match_id}/place-searches/{search_id}", authed(h.event.GetSearch)).Methods(http.MethodGet)
	api.Handle("/matches/{match_id}/place-searches/{search_id}/results", authed(h.event.Submit)).Methods(http.MethodPost)

	api.Handle("/config", middleware.OptionalAuth(issuer, h.access)(http.HandlerFunc(h.config.Get))).Methods(http.MethodGet)

	admin := api.PathPrefix("/admin").Subrouter()
	requireAdmin := middleware.RequireAdmin(h.admins)
	adminOnly := func(fn handler.UserHandlerFunc) http.Handler {
		return requireAuth(requireAdmin(handler.WithUser(fn)))
	}
	admin.Handle("/reports", adminOnly(h.report.List)).Methods(http.MethodGet)
	admin.Handle("/reports/{id}/review", adminOnly(h.report.Review)).Methods(http.MethodPost)
	oc := h.onlineConf
	admin.Handle("/me", authed(oc.Me)).Methods(http.MethodGet)
	admin.Handle("/scopes", adminOnly(oc.Scopes)).Methods(http.MethodGet)
	admin.Handle("/configs", adminOnly(oc.ListConfigs)).Methods(http.MethodGet)
	admin.Handle("/configs", adminOnly(oc.CreateConfig)).Methods(http.MethodPost)
	admin.Handle("/configs/{config_id}", adminOnly(oc.GetConfig)).Methods(http.MethodGet)
	admin.Handle("/configs/{config_id}", adminOnly(oc.UpdateConfig)).Methods(http.MethodPut)
	admin.Handle("/configs/{config_id}", adminOnly(oc.DeleteConfig)).Methods(http.MethodDelete)
	admin.Handle("/configs/{config_id}/evaluate", adminOnly(oc.Evaluate)).Methods(http.MethodGet)
	admin.Handle("/configs/{config_id}/overrides", adminOnly(oc.SetOverride)).Methods(http.MethodPost)
	admin.Handle("/configs/{config_id}/overrides/{user_id}", adminOnly(oc.DeleteOverride)).Methods(http.MethodDelete)
	admin.Handle("/history", adminOnly(oc.History)).Methods(http.MethodGet)
	admin.Handle("/history/{history_id}/revert", adminOnly(oc.RevertHistory)).Methods(http.MethodPost)
	admin.Handle("/admins", adminOnly(oc.ListAdmins)).Methods(http.MethodGet)
	admin.Handle("/admins", adminOnly(oc.AddAdmin)).Methods(http.MethodPost)
	admin.Handle("/admins/{user_id}", adminOnly(oc.RemoveAdmin)).Methods(http.MethodDelete)

	return r
}
