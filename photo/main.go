package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	httpapi "github.com/3dev/photo/api/http"
	natsapi "github.com/3dev/photo/api/nats"
	"github.com/3dev/photo/config"
	"github.com/3dev/photo/db"
	"github.com/3dev/photo/migrations"
	"github.com/3dev/photo/service"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/nats-io/nats.go"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

func main() {
	cfg, err := config.Load("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "load config failed: %v\n", err)
		os.Exit(1)
	}
	initLogger(cfg.AppEnv, cfg.LogLevel)

	if cfg.MongoURI == "" {
		slog.Error("MONGO_URI environment variable is required")
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	mongoClient, err := mongo.Connect(options.Client().ApplyURI(cfg.MongoURI))
	if err != nil {
		slog.ErrorContext(ctx, "mongo connect failed", "error", err)
		os.Exit(1)
	}
	defer func() {
		dc, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = mongoClient.Disconnect(dc)
	}()
	pingCtx, pingCancel := context.WithTimeout(ctx, 10*time.Second)
	if err := mongoClient.Ping(pingCtx, readpref.Primary()); err != nil {
		pingCancel()
		slog.ErrorContext(ctx, "mongo ping failed", "error", err)
		os.Exit(1)
	}
	pingCancel()

	database := mongoClient.Database(cfg.MongoDB)
	if err := migrations.EnsureIndexes(ctx, func(name string) migrations.IndexCreator {
		return database.Collection(name).Indexes()
	}); err != nil {
		slog.ErrorContext(ctx, "migrations failed", "error", err)
		os.Exit(1)
	}

	nc, err := nats.Connect(cfg.NATSURL, nats.RetryOnFailedConnect(true), nats.MaxReconnects(-1))
	if err != nil {
		slog.ErrorContext(ctx, "nats connect failed", "error", err)
		os.Exit(1)
	}
	defer nc.Close()

	js, err := nc.JetStream()
	if err != nil {
		slog.ErrorContext(ctx, "jetstream init failed", "error", err)
		os.Exit(1)
	}
	if err := natsapi.EnsureStream(js, cfg.StreamName); err != nil {
		slog.ErrorContext(ctx, "ensure stream failed", "error", err)
		os.Exit(1)
	}

	photoRepo := db.NewPhotoRepo(db.NewMongoCollectionAdapter(database.Collection("photos")))
	personRepo := db.NewPersonRepo(db.NewMongoCollectionAdapter(database.Collection("people")))
	storage := db.NewLocalStorage(cfg.StorageRoot)
	processor := service.NewImageProcessor(cfg.MaxFileSizeBytes, cfg.ThumbnailMaxEdge)
	publisher := natsapi.NewPublisher(js)
	sseHub := service.NewSSEHub()

	var vectorStore service.FaceVectorStore
	if cfg.QdrantHost != "" {
		qs, err := db.ConnectQdrant(cfg.QdrantHost, cfg.QdrantPort, cfg.QdrantAPIKey, cfg.QdrantCollection)
		if err != nil {
			slog.ErrorContext(ctx, "qdrant connect failed", "error", err)
			os.Exit(1)
		}
		defer func() { _ = qs.Close() }()
		qCtx, qCancel := context.WithTimeout(ctx, 15*time.Second)
		if err := qs.EnsureCollection(qCtx); err != nil {
			qCancel()
			slog.ErrorContext(ctx, "ensure qdrant collection failed", "error", err)
			os.Exit(1)
		}
		qCancel()
		vectorStore = qs
		slog.InfoContext(ctx, "qdrant vector store ready", "host", cfg.QdrantHost, "port", cfg.QdrantPort, "collection", cfg.QdrantCollection)
	}

	photoSvc := service.NewPhotoService(photoRepo, personRepo, storage, processor, publisher, sseHub, vectorStore, cfg.SuggestionThreshold, cfg.SuggestionTopK)
	if vectorStore != nil {
		bCtx, bCancel := context.WithTimeout(ctx, 60*time.Second)
		if n, err := photoSvc.BackfillVectorsIfEmpty(bCtx); err != nil {
			slog.WarnContext(ctx, "qdrant backfill failed", "error", err)
		} else if n > 0 {
			slog.InfoContext(ctx, "qdrant backfilled tagged faces", "count", n)
		}
		bCancel()
	}

	consumer := natsapi.NewConsumer(js, photoSvc, cfg.ConsumerName)
	sub, err := consumer.Start()
	if err != nil {
		slog.ErrorContext(ctx, "start consumer failed", "error", err)
		os.Exit(1)
	}
	defer func() { _ = sub.Drain() }()

	e := echo.New()
	e.Use(middleware.Recover())
	e.Use(middleware.RequestLogger())
	httpapi.NewHandler(photoSvc, sseHub, cfg.MaxFileSizeBytes).RegisterRoutes(e)

	slog.InfoContext(ctx, "starting photo service", "address", cfg.ServerAddress)
	if err := (echo.StartConfig{Address: cfg.ServerAddress, HideBanner: true}).Start(ctx, e); err != nil {
		slog.ErrorContext(ctx, "photo server exited", "error", err)
		os.Exit(1)
	}
}

func initLogger(env, level string) {
	var lvl slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: lvl}
	var handler slog.Handler = slog.NewJSONHandler(os.Stdout, opts)
	if strings.ToLower(env) == "development" {
		handler = slog.NewTextHandler(os.Stdout, opts)
	}
	slog.SetDefault(slog.New(handler))
}
