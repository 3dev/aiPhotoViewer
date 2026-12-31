package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	httpapi "github.com/3dev/face-scan/api/http"
	natsapi "github.com/3dev/face-scan/api/nats"
	"github.com/3dev/face-scan/config"
	"github.com/3dev/face-scan/service"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/nats-io/nats.go"
)

func main() {
	cfg, err := config.Load("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "load config failed: %v\n", err)
		os.Exit(1)
	}
	initLogger(cfg.AppEnv, cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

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

	scanner := service.NewScanService(cfg.StorageRoot, cfg.DetectorURL, cfg.DetectorTimeout)
	publisher := natsapi.NewPublisher(js)
	consumer := natsapi.NewConsumer(js, scanner, publisher, cfg.ConsumerName)
	sub, err := consumer.Start()
	if err != nil {
		slog.ErrorContext(ctx, "start consumer failed", "error", err)
		os.Exit(1)
	}
	defer func() { _ = sub.Drain() }()

	e := echo.New()
	e.Use(middleware.Recover())
	httpapi.RegisterRoutes(e)

	slog.InfoContext(ctx, "starting face-scan service", "address", cfg.ServerAddress)
	if err := (echo.StartConfig{Address: cfg.ServerAddress, HideBanner: true}).Start(ctx, e); err != nil {
		slog.ErrorContext(ctx, "face-scan server exited", "error", err)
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
