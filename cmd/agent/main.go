package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/BeDCAF/singV-agent/internal/app"
	"github.com/BeDCAF/singV-agent/internal/config"
)

func main() {
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	logger := slog.Default()

	cfgPath := flag.String("c", "/opt/singV-agent/config.json", "path to agent JSON config file")
	flag.Parse()
	cfg, err := config.LoadConfig(logger, *cfgPath)
	if err != nil {
		logger.Error("load config", "err", err)
		os.Exit(1)
	}

	app, err := app.NewApp(ctx, cfg, logger)
	if err != nil {
		logger.Error("start agent", "err", err)
		os.Exit(1)
	}

	if err := app.Run(); err != nil {
		logger.Error("app stopped with error", "err", err)
		os.Exit(1)
	}
	logger.Info("app stopped cleanly")
}
