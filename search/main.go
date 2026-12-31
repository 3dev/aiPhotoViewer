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

	httpapi "github.com/3dev/search/api/http"
	natsapi "github.com/3dev/search/api/nats"
	"github.com/3dev/search/config"
	"github.com/3dev/search/db"
	"github.com/3dev/search/migrations"
	"github.com/3dev/search/service"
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

	repo := db.NewSearchRepo(
		db.NewMongoCollectionAdapter(database.Collection("indexed_photos")),
		db.NewMongoCollectionAdapter(database.Collection("person_stats")),
	)
	svc := service.NewSearchService(repo)

	consumer := natsapi.NewConsumer(js, svc)
	subs, err := consumer.Start()
	if err != nil {
		slog.ErrorContext(ctx, "start search consumers failed", "error", err)
		os.Exit(1)
	}
	defer func() {
		for _, sub := range subs {
			_ = sub.Drain()
		}
	}()

	e := echo.New()
	e.Use(middleware.Recover())
	e.Use(middleware.RequestLogger())
	httpapi.NewHandler(svc).RegisterRoutes(e)

	slog.InfoContext(ctx, "starting search service", "address", cfg.ServerAddress)
	if err := (echo.StartConfig{Address: cfg.ServerAddress, HideBanner: true}).Start(ctx, e); err != nil {
		slog.ErrorContext(ctx, "search server exited", "error", err)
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
