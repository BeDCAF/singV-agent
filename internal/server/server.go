package server

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/BeDCAF/singV-agent/internal/config"
	"github.com/BeDCAF/singV-agent/internal/core"
)

type Server struct {
	cfg  *config.ServerConfig
	log  *slog.Logger
	http *http.Server
}

func NewServer(cfg *config.ServerConfig, box *core.BoxManager, log *slog.Logger) *Server {
	mux := http.NewServeMux()

	h := NewHandlers(box, log, cfg.Token)
	h.Register(mux)

	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))

	return &Server{
		cfg: cfg,
		log: log,
		http: &http.Server{
			Addr:              addr,
			Handler:           mux,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      60 * time.Second,
			IdleTimeout:       30 * time.Second,
			MaxHeaderBytes:    32 << 10,
		},
	}
}

func (s *Server) Start() error {
	var err error

	switch s.cfg.TLS.Mode {
	case "none":
		err = s.http.ListenAndServe()
	case "tls":
		err = s.http.ListenAndServeTLS(
			s.cfg.TLS.CertFile,
			s.cfg.TLS.KeyFile,
		)
	}

	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}

	return err
}

func (s *Server) Stop(ctx context.Context) error {
	return s.http.Shutdown(ctx)
}
