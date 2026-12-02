package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/elastic/go-elasticsearch/v9"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	authv1 "kvmm/api/gen/auth/v1"
	"kvmm/internal/authgrpc"
	"kvmm/internal/config"
	authHandler "kvmm/internal/handler/auth"
	searchhandler "kvmm/internal/handler/search"
	"kvmm/internal/logging"
	"kvmm/internal/mailer"
	"kvmm/internal/repository"
	authusecase "kvmm/internal/usecase/auth"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		panic(err)
	}
	logger, debug, err := logging.NewWithOptions(logging.Options{
		Mode: cfg.Logging.Mode, Directory: cfg.Logging.Directory, RetentionDays: cfg.Logging.RetentionDays, Service: "auth",
	})
	if err != nil {
		panic(err)
	}
	logging.SetDefault(logger)
	defer logger.Sync()
	ttl, err := cfg.Redis.TTLDuration()
	if err != nil {
		logger.Fatal("invalid Redis session TTL", zap.Error(err))
	}
	rdb := redis.NewClient(&redis.Options{Addr: cfg.Redis.Addr, Password: cfg.Redis.Password, DB: cfg.Redis.DB})
	defer rdb.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	sessions, err := repository.NewRedisSessionRepository(rdb, ttl)
	if err == nil {
		err = sessions.Ping(ctx)
	}
	cancel()
	if err != nil {
		logger.Fatal("Redis unavailable", zap.Error(err))
	}
	dbctx, dbcancel := context.WithTimeout(context.Background(), 10*time.Second)
	db, err := repository.NewPool(dbctx, cfg.DatabaseURL, logger, debug)
	dbcancel()
	if err != nil {
		logger.Fatal("database connection failed", zap.Error(err))
	}
	defer db.Close()
	profiles := repository.NewProfileRepository(db)
	sender := mailer.New(mailer.SMTPSettings{Host: cfg.SMTP.Host, Port: cfg.SMTP.Port, Username: cfg.SMTP.Username, Password: cfg.SMTP.Password, From: cfg.SMTP.From, FromName: cfg.SMTP.FromName, LogoURL: cfg.SMTP.LogoURL})
	uc := authusecase.New(profiles, sessions, sender)
	elasticClient, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{cfg.Elasticsearch.URL}})
	if err != nil {
		logger.Fatal("elasticsearch client failed", zap.Error(err))
	}
	authHTTPHandler := authHandler.NewAuthHandler(uc)
	authSearch := searchhandler.NewHandler(elasticClient)
	authHTTPHandler.SetSearchClient(authSearch)
	httpServer := &http.Server{Addr: cfg.Auth.HTTPAddr, Handler: authHandler.NewRouter(authHTTPHandler), ReadHeaderTimeout: 5 * time.Second}
	listener, err := net.Listen("tcp", cfg.Auth.GRPCAddr)
	if err != nil {
		logger.Fatal("gRPC listen failed", zap.Error(err))
	}
	grpcServer := grpc.NewServer(grpc.UnaryInterceptor(logging.UnaryServerRequestIDInterceptor))
	authv1.RegisterSessionServiceServer(grpcServer, authgrpc.NewServer(sessions))
	go func() {
		if err := grpcServer.Serve(listener); err != nil {
			logger.Error("gRPC server stopped", zap.Error(err))
		}
	}()
	go func() {
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatal("auth HTTP server failed", zap.Error(err))
		}
	}()
	logger.Info("auth service started", zap.String("http", cfg.Auth.HTTPAddr), zap.String("grpc", cfg.Auth.GRPCAddr))
	signalCh := make(chan os.Signal, 1)
	signal.Notify(signalCh, syscall.SIGINT, syscall.SIGTERM)
	<-signalCh
	shutdown, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelShutdown()
	_ = httpServer.Shutdown(shutdown)
	grpcServer.GracefulStop()
}
