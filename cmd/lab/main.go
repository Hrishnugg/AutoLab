package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/Hrishnugg/AutoLab/internal/app"
	"github.com/Hrishnugg/AutoLab/internal/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: cfg.LogLevel(),
	}))

	application, err := app.New(context.Background(), cfg, logger)
	if err != nil {
		logger.Error("failed to initialize app", "error", err)
		os.Exit(1)
	}

	if err := application.Run(context.Background()); err != nil {
		logger.Error("app exited with error", "error", err)
		os.Exit(1)
	}
}
