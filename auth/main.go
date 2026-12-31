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

	httpapi "github.com/3dev/auth/api/http"
	"github.com/3dev/auth/config"
	"github.com/3dev/auth/db"
	"github.com/3dev/auth/migrations"
	"github.com/3dev/auth/service"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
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

	if cfg.MongoURI == "" || len(cfg.JWTSecret) < 16 {
		slog.Error("MONGO_URI and JWT_SECRET (min 16 bytes) environment variables are required")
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

	userRepo := db.NewUserRepo(db.NewMongoCollectionAdapter(database.Collection("users")))
	tokenRepo := db.NewTokenRepo(db.NewMongoCollectionAdapter(database.Collection("refresh_tokens")))
	authSvc := service.NewAuthService(userRepo, tokenRepo, cfg.JWTSecret, cfg.AccessTokenTTL, cfg.RefreshTokenTTL, cfg.BcryptCost)

	e := echo.New()
	e.Use(middleware.Recover())
	e.Use(middleware.RequestLogger())

	httpapi.NewHandler(authSvc, cfg.CookieSecure).RegisterRoutes(e)

	slog.InfoContext(ctx, "starting auth service", "address", cfg.ServerAddress)
	sc := echo.StartConfig{Address: cfg.ServerAddress, HideBanner: true}
	if err := sc.Start(ctx, e); err != nil {
		slog.ErrorContext(ctx, "auth server exited with error", "error", err)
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
