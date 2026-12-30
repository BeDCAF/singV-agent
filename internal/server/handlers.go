package server

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/BeDCAF/singV-agent/internal/core"
)

type Handlers struct {
	mu    sync.Mutex
	box   *core.BoxManager
	log   *slog.Logger
	token string
}

func NewHandlers(box *core.BoxManager, log *slog.Logger, token string) *Handlers {
	return &Handlers{box: box, log: log, token: token}
}

func (h *Handlers) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /config", h.requireAuth(h.handlerApplyConfig))
	mux.HandleFunc("POST /start", h.requireAuth(h.handlerStart))
	mux.HandleFunc("POST /stop", h.requireAuth(h.handlerStop))
	mux.HandleFunc("POST /reload", h.requireAuth(h.handlerReload))
	mux.HandleFunc("GET /status", h.requireAuth(h.handlerStatus))
}

func (h *Handlers) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !h.authorized(r) {
			h.log.Warn("unauthorized", "path", r.URL.Path)
			h.writeError(w, http.StatusUnauthorized, errors.New("unauthorized"))
			return
		}
		next(w, r)
	}
}

func (h *Handlers) authorized(r *http.Request) bool {
	got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	return subtle.ConstantTimeCompare([]byte(got), []byte(h.token)) == 1
}

func (h *Handlers) writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (h *Handlers) writeError(w http.ResponseWriter, status int, err error) {
	h.writeJSON(w, status, ErrorDTO{
		Message: err.Error(),
		Time:    time.Now(),
	})
}

func (h *Handlers) handlerReload(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if err := h.box.Reload(); err != nil {
		h.log.Error("reload failed", "err", err)
		h.writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h *Handlers) handlerStart(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if err := h.box.Start(); err != nil {
		if errors.Is(err, core.ErrAlreadyRunning) {
			h.log.Warn("start: already running")
			h.writeError(w, http.StatusConflict, err)
			return
		}
		h.log.Error("start failed", "err", err)
		h.writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h *Handlers) handlerStop(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if err := h.box.Stop(); err != nil {
		if errors.Is(err, core.ErrNotRunning) {
			h.log.Warn("stop: not running")
			h.writeError(w, http.StatusConflict, err)
			return
		}
		h.log.Error("stop failed", "err", err)
		h.writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (h *Handlers) handlerStatus(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.writeJSON(w, http.StatusOK, StatusDTO{
		Running: h.box.IsRunning(),
		Time:    time.Now(),
	})
}

func (h *Handlers) handlerApplyConfig(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()

	body := http.MaxBytesReader(w, r.Body, 10*1024*1024)
	data, err := io.ReadAll(body)
	if err != nil {
		h.log.Warn("read config body", "err", err)
		h.writeError(w, http.StatusBadRequest, err)
		return
	}

	if !json.Valid(data) {
		h.log.Warn("invalid JSON in config")
		h.writeError(w, http.StatusBadRequest, errors.New("invalid JSON"))
		return
	}

	if err := h.box.ApplyConfig(data); err != nil {
		h.log.Error("apply config failed", "err", err)
		h.writeError(w, http.StatusInternalServerError, err)
		return
	}

	if err := h.box.Reload(); err != nil {
		h.log.Error("reload after config apply failed", "err", err)
		h.writeError(w, http.StatusInternalServerError, err)
		return
	}

	w.WriteHeader(http.StatusOK)
}
