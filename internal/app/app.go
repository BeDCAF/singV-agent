package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/BeDCAF/singV-agent/internal/config"
	"github.com/BeDCAF/singV-agent/internal/core"
	"github.com/BeDCAF/singV-agent/internal/server"
)

type App struct {
	ctx context.Context
	cfg *config.AgentConfig
	log *slog.Logger
	box *core.BoxManager
	srv *server.Server
}

func NewApp(ctx context.Context, cfg *config.AgentConfig, log *slog.Logger) (*App, error) {
	if ctx == nil {
		return nil, fmt.Errorf("ctx not specified")
	}

	if log == nil {
		log = slog.Default()
	}

	box := core.NewBoxManager(ctx, cfg.ConfigPath)
	srv := server.NewServer(&cfg.Server, box, log)

	return &App{
		ctx: ctx,
		cfg: cfg,
		log: log,
		srv: srv,
		box: box,
	}, nil
}

func (a *App) Run() error {
	errCh := make(chan error, 1)

	go func() {
		errCh <- a.srv.Start()
	}()

	a.log.Info("server started")

	var runErr error

	select {
	case <-a.ctx.Done():
		a.log.Info("shutdown signal received")

	case err := <-errCh:
		if err != nil {
			runErr = fmt.Errorf("server failed: %w", err)
		}
	}

	return errors.Join(runErr, a.shutdown())
}

func (a *App) shutdown() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var errs []error

	if err := a.srv.Stop(ctx); err != nil {
		errs = append(errs, fmt.Errorf("server stop: %w", err))
	} else {
		a.log.Info("agent-server stop done")
	}

	if err := a.box.Stop(); err != nil && !errors.Is(err, core.ErrNotRunning) {
		errs = append(errs, fmt.Errorf("box stop: %w", err))
	} else {
		a.log.Info("sing-box stop done")
	}

	return errors.Join(errs...)
}
