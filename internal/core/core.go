package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
)

var (
	ErrAlreadyRunning = errors.New("instance already running")
	ErrNotRunning     = errors.New("no instance running")
)

type BoxManager struct {
	mu         sync.Mutex
	current    *box.Box
	ctx        context.Context
	configPath string
}

func NewBoxManager(ctx context.Context, configPath string) *BoxManager {
	return &BoxManager{
		ctx:        include.Context(ctx),
		configPath: configPath,
	}
}

func (m *BoxManager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.current != nil {
		return ErrAlreadyRunning
	}

	instance, err := load(m.ctx, m.configPath)
	if err != nil {
		return fmt.Errorf("load: %w", err)
	}

	if err := instance.Start(); err != nil {
		instance.Close()
		return fmt.Errorf("start: %w", err)
	}

	m.current = instance
	return nil
}

func (m *BoxManager) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.current == nil {
		return ErrNotRunning
	}

	instance := m.current
	m.current = nil

	if err := instance.Close(); err != nil {
		return fmt.Errorf("close: %w", err)
	}

	return nil
}

func (m *BoxManager) Reload() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	newInstance, err := load(m.ctx, m.configPath)
	if err != nil {
		return fmt.Errorf("load: %w", err)
	}

	old := m.current
	if old != nil {
		m.current = nil
		if err := old.Close(); err != nil {
			newInstance.Close()
			m.current = old
			return fmt.Errorf("close old: %w", err)
		}
	}

	if err := newInstance.Start(); err != nil {
		newInstance.Close()

		if restored := m.tryRestoreLocked(); restored != nil {
			m.current = restored
			return fmt.Errorf("start new: %w (rolled back to backup)", err)
		}

		return fmt.Errorf("start new: %w", err)
	}

	m.current = newInstance
	return nil
}

func (m *BoxManager) IsRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.current != nil
}

func (m *BoxManager) ApplyConfig(data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	tmp := m.configPath + ".tmp"
	backup := m.configPath + ".backup"

	existing, err := os.ReadFile(m.configPath)
	hasExisting := err == nil && len(existing) > 0

	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("read config file %q: %w", m.configPath, err)
	}

	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write tmp file %q: %w", tmp, err)
	}

	if !hasExisting {
		if err := os.Rename(tmp, m.configPath); err != nil {
			return fmt.Errorf("rename tmp file %q: %w", tmp, err)
		}
		return nil
	}

	if err := os.Rename(m.configPath, backup); err != nil {
		return fmt.Errorf("backup config %q to %q: %w", m.configPath, backup, err)
	}

	if err := os.Rename(tmp, m.configPath); err != nil {
		if rerr := os.Rename(backup, m.configPath); rerr != nil {
			return fmt.Errorf("rename tmp %q: %w (restore backup also failed: %v)", tmp, err, rerr)
		}
		return fmt.Errorf("rename tmp file %q: %w", tmp, err)
	}

	return nil
}

func (m *BoxManager) tryRestoreLocked() *box.Box {
	backupPath := m.configPath + ".backup"
	if _, err := os.Stat(backupPath); err != nil {
		return nil
	}

	inst, err := load(m.ctx, backupPath)
	if err != nil {
		return nil
	}

	if err := inst.Start(); err != nil {
		inst.Close()
		return nil
	}

	_ = os.Rename(backupPath, m.configPath)

	return inst
}

func load(ctx context.Context, configPath string) (*box.Box, error) {
	config, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("read file %q: %w", configPath, err)
	}

	options, err := json.UnmarshalExtendedContext[option.Options](ctx, config)
	if err != nil {
		return nil, fmt.Errorf("unmarshal json %q: %w", configPath, err)
	}

	instance, err := box.New(box.Options{Context: ctx, Options: options})
	if err != nil {
		return nil, fmt.Errorf("create instance: %w", err)
	}

	return instance, nil
}
