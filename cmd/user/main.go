package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/elastic/go-elasticsearch/v9"
	"github.com/gorilla/mux"
	"go.uber.org/zap"
	"google.golang.org/grpc"

	userv1 "kvmm/api/gen/user/v1"
	"kvmm/internal/authgrpc"
	"kvmm/internal/config"
	attachmenthandler "kvmm/internal/handler/attachment"
	"kvmm/internal/handler/chat"
	"kvmm/internal/handler/profile"
	searchhandler "kvmm/internal/handler/search"
	socialhandler "kvmm/internal/handler/social"
	stickerhandler "kvmm/internal/handler/sticker"
	"kvmm/internal/logging"
	"kvmm/internal/metrics"
	"kvmm/internal/repository"
	attachmentusecase "kvmm/internal/usecase/attachment"
	chatusecase "kvmm/internal/usecase/chat"
	profileusecase "kvmm/internal/usecase/profile"
	searchusecase "kvmm/internal/usecase/search"
	sessionusecase "kvmm/internal/usecase/session"
	"kvmm/internal/usecase/social"
	"kvmm/internal/usecase/socialprivacy"
	stickerusecase "kvmm/internal/usecase/sticker"
	"kvmm/internal/usergrpc"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		panic(err)
	}
	logger, debug, err := logging.New(cfg.Logging.Mode)
	if err != nil {
		panic(err)
	}
	logging.SetDefault(logger)
	defer logger.Sync()
	target := cfg.Auth.GRPCAddr
	if strings.HasPrefix(target, ":") {
		target = "auth" + target
	}
	sessions, err := authgrpc.Dial(target)
	if err != nil {
		logger.Fatal("auth gRPC connection failed", zap.Error(err))
	}
	defer sessions.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	db, err := repository.NewPool(ctx, cfg.DatabaseURL, logger, debug)
	cancel()
	if err != nil {
		logger.Fatal("database connection failed", zap.Error(err))
	}
	defer db.Close()
	sessionReader := sessionusecase.New(sessions)
	profiles := repository.NewProfileRepository(db)
	directory := profileusecase.NewDirectory(profiles, socialprivacy.New(repository.NewSocialPrivacyRepository(db)))
	grpcListener, err := net.Listen("tcp", cfg.User.GRPCAddr)
	if err != nil {
		logger.Fatal("user gRPC listen failed", zap.Error(err))
	}
	grpcServer := grpc.NewServer()
	userv1.RegisterUserServiceServer(grpcServer, usergrpc.NewServer(directory))
	go func() {
		if err := grpcServer.Serve(grpcListener); err != nil {
			logger.Error("user gRPC server stopped", zap.Error(err))
		}
	}()
	avatars := repository.NewAvatarRepository(db, cfg.Media.Dir, cfg.Media.PublicURL)
	interests := repository.NewInterestRepository(db)
	chats := repository.NewChatRepository(db)
	messages := repository.NewMessageRepository(db)
	profileUC := profileusecase.New(directory, avatars, sessionReader, interests)
	chatUC := chatusecase.New(chats, messages, sessionReader)
	elasticClient, err := elasticsearch.NewClient(elasticsearch.Config{Addresses: []string{cfg.Elasticsearch.URL}})
	if err != nil {
		logger.Fatal("elasticsearch client failed", zap.Error(err))
	}
	searchService := searchusecase.New(repository.NewSearchRepository(elasticClient))
	searchHandler := searchhandler.NewHandler(searchService)
	searchService.ReadVisibleProfiles = directory.ReadVisibleProfilesByUIDs
	searchService.Sessions = sessionReader
	searchCtx, searchCancel := context.WithTimeout(context.Background(), 2*time.Minute)
	count, err := searchusecase.Backfill(searchCtx, profiles.ListForSearch, searchService.IndexProfiles)
	searchCancel()
	if err != nil {
		logger.Warn("search backfill incomplete", zap.Error(err), zap.Int("indexed", count))
	} else {
		logger.Info("search backfill completed", zap.Int("indexed", count))
	}
	router := http.NewServeMux()
	profileHTTPHandler := profile.NewProfileHandler(profileUC)
	profileUC.SetSearchIndex(searchService)
	chatHTTPHandler := chat.NewChatHandler(chatUC, sessionReader, cfg.Frontend.Origin)
	attachments := attachmenthandler.New(attachmentusecase.New(repository.NewAttachmentRepository(db, cfg.Media.Dir+"-attachments"), sessionReader))
	stickers := stickerhandler.New(stickerusecase.NewUser(repository.NewStickerRepository(db), sessionReader))
	userRouter := newUserRouter(profileHTTPHandler, chatHTTPHandler, searchHandler, cfg, attachments, stickers)
	router.Handle("/", userRouter)
	server := &http.Server{Addr: cfg.User.HTTPAddr, Handler: router, ReadHeaderTimeout: 5 * time.Second}
	features := social.New(repository.NewSocialRepository(db), repository.NewOnlineConfRepository(db), repository.NewSocialMessageRepository(db))
	features.SetMessageEditedNotifier(chatHTTPHandler.NotifyMessageEdited)
	features.SetMessageDeletedNotifier(chatHTTPHandler.NotifyMessageDeleted)
	workerCtx, stopWorker := context.WithCancel(context.Background())
	defer stopWorker()
	go features.Run(workerCtx, func(message string, err error) { logger.Warn(message, zap.Error(err)) })
	server.Handler = socialhandler.New(features, sessionReader).Handler(server.Handler)
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Fatal("user service failed", zap.Error(err))
		}
	}()
	logger.Info("user service started", zap.String("addr", cfg.User.HTTPAddr), zap.String("grpc", cfg.User.GRPCAddr))
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	shutdown, cancelShutdown := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelShutdown()
	_ = server.Shutdown(shutdown)
	grpcServer.GracefulStop()
}

func newUserRouter(profileHandler *profile.ProfileHandler, chatHandler *chat.ChatHandler, searchHandler *searchhandler.Handler, cfg config.Config, attachments *attachmenthandler.Handler, stickers *stickerhandler.Handler) http.Handler {
	router := mux.NewRouter()
	router.Use(metrics.RouteMiddleware)
	router.Handle("/metrics", metrics.Handler()).Methods(http.MethodGet)
	router.HandleFunc("/api/profile/update", profileHandler.Update).Methods(http.MethodPatch)
	router.HandleFunc("/api/profiles/find", profileHandler.Find).Methods(http.MethodGet)
	router.HandleFunc("/api/profiles/popular", profileHandler.Popular).Methods(http.MethodGet)
	router.HandleFunc("/api/profiles/search", searchHandler.Profiles).Methods(http.MethodGet)
	router.HandleFunc("/api/profiles/{uid}/interests", profileHandler.Interests).Methods(http.MethodGet)
	router.HandleFunc("/api/profile/avatar", profileHandler.UploadAvatar).Methods(http.MethodPost)
	router.HandleFunc("/api/profile/interests", profileHandler.AddInterest).Methods(http.MethodPost)
	router.HandleFunc("/api/profile/interests/{uid}", profileHandler.DeleteInterest).Methods(http.MethodDelete)
	router.HandleFunc("/api/profile/avatars", profileHandler.ListAvatars).Methods(http.MethodGet)
	router.HandleFunc("/api/profile/avatars/{uid}", profileHandler.DeleteAvatar).Methods(http.MethodDelete)
	if attachments != nil {
		router.HandleFunc("/api/attachments", attachments.Upload).Methods(http.MethodPost)
		router.HandleFunc("/api/attachments/{uid}", attachments.Download).Methods(http.MethodGet)
	}
	if stickers != nil {
		router.HandleFunc("/api/sticker-packs", stickers.List).Methods(http.MethodGet)
		router.HandleFunc("/api/sticker-packs/mine", stickers.Mine).Methods(http.MethodGet)
		router.HandleFunc("/api/sticker-packs/{uid}", stickers.Detail).Methods(http.MethodGet)
		router.HandleFunc("/api/sticker-packs/{uid}/install", stickers.Change).Methods(http.MethodPut, http.MethodDelete)
	}
	router.PathPrefix("/api/media/").Handler(http.StripPrefix("/api/media/", http.FileServer(http.Dir(cfg.Media.Dir))))
	router.HandleFunc("/api/chats/list", chatHandler.List).Methods(http.MethodGet)
	router.HandleFunc("/api/chats/detail", chatHandler.Detail).Methods(http.MethodGet)
	router.HandleFunc("/api/chats/messages", chatHandler.Messages).Methods(http.MethodGet)
	router.HandleFunc("/api/chats/send", chatHandler.Send).Methods(http.MethodPost)
	router.HandleFunc("/api/chats/create", chatHandler.Create).Methods(http.MethodPost)
	router.HandleFunc("/api/chats/ws", chatHandler.WebSocket).Methods(http.MethodGet)
	return metrics.HTTPMiddleware("user", router)
}
