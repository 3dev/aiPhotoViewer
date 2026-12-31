package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	httpapi "github.com/3dev/api-gateway/api/http"
	"github.com/3dev/api-gateway/config"
	"github.com/3dev/api-gateway/service"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

func main() {
	cfg, err := config.Load("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "load config failed: %v\n", err)
		os.Exit(1)
	}
	initLogger(cfg.AppEnv, cfg.LogLevel)

	if len(cfg.JWTSecret) < 16 {
		slog.Error("JWT_SECRET (min 16 bytes) environment variable is required")
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	verifier := service.NewJWTService(cfg.JWTSecret)
	proxy := service.NewProxyService(
		cfg.AuthServiceURL,
		cfg.PhotoServiceURL,
		cfg.SearchServiceURL,
		cfg.RequestTimeout,
		cfg.UploadTimeout,
	)

	e := echo.New()
	e.Use(middleware.Recover())
	e.Use(middleware.RequestLogger())
	e.Use(httpapi.StripIdentityHeadersMiddleware())

	httpapi.NewHandler(proxy, verifier).RegisterRoutes(e)

	slog.InfoContext(ctx, "starting api-gateway", "address", cfg.ServerAddress)
	if err := (echo.StartConfig{Address: cfg.ServerAddress, HideBanner: true}).Start(ctx, e); err != nil {
		slog.ErrorContext(ctx, "api-gateway exited", "error", err)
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
