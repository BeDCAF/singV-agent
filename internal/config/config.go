package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
)

const (
	defaultPath     = "/etc/sing-box/config.json"
	defaultProtocol = "rest"
	defaultTlsMode  = "none"
)

type TLSConfig struct {
	Mode     string `json:"mode"`
	CertFile string `json:"cert_file"`
	KeyFile  string `json:"key_file"`
}

type ServerConfig struct {
	Host     string    `json:"host"`
	Port     int       `json:"port"`
	Protocol string    `json:"protocol"`
	TLS      TLSConfig `json:"tls"`
	Token    string    `json:"token"`
}

type AgentConfig struct {
	Server     ServerConfig `json:"server"`
	ConfigPath string       `json:"config"`
}

func (cfg *AgentConfig) applyDefaults() []string {
	var applied []string

	if cfg.ConfigPath == "" {
		cfg.ConfigPath = defaultPath
		applied = append(applied, fmt.Sprintf("config path defaulted to %q", defaultPath))
	}

	if cfg.Server.Protocol == "" {
		cfg.Server.Protocol = defaultProtocol
		applied = append(applied, fmt.Sprintf("protocol defaulted to %q", defaultProtocol))
	}

	if cfg.Server.TLS.Mode == "" {
		cfg.Server.TLS.Mode = defaultTlsMode
		applied = append(applied, fmt.Sprintf("tls.mode defaulted to %q", defaultTlsMode))
	}

	return applied
}

func (cfg *AgentConfig) validate() error {
	if cfg.Server.Host == "" {
		return errors.New("server.host is required")
	}
	if cfg.Server.Token == "" || len(cfg.Server.Token) < 32 {
		return errors.New("the token is missing or its length is less than 32 bytes")
	}
	if cfg.Server.Port < 1 || cfg.Server.Port > 65535 {
		return fmt.Errorf("server.port out of range: %d", cfg.Server.Port)
	}

	switch cfg.Server.Protocol {
	case "rest":
	default:
		return fmt.Errorf("server.protocol: unknown value %q", cfg.Server.Protocol)
	}

	switch cfg.Server.TLS.Mode {
	case "none":
	case "tls":
		if cfg.Server.TLS.CertFile == "" || cfg.Server.TLS.KeyFile == "" {
			return errors.New("tls.mode=tls requires cert_file and key_file")
		}
	default:
		return fmt.Errorf("tls.mode: unknown value %q", cfg.Server.TLS.Mode)
	}

	return nil
}

func LoadConfig(log *slog.Logger, path string) (*AgentConfig, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config file %q: %w", path, err)
	}

	var agentConfig AgentConfig
	if err := json.Unmarshal(b, &agentConfig); err != nil {
		return nil, fmt.Errorf("parse config %q: %w", path, err)
	}

	for _, note := range agentConfig.applyDefaults() {
		log.Info("config default applied", "file", path, "detail", note)
	}

	if err := agentConfig.validate(); err != nil {
		return nil, fmt.Errorf("validate config %q: %w", path, err)
	}

	return &agentConfig, nil
}
