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

	if err := instance.Close(); err != nil {
		return fmt.Errorf("close: %w", err)
	}

	m.current = nil

	return nil
}

func (m *BoxManager) Reload() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	newInstance, err := load(m.ctx, m.configPath)
	if err != nil {
		if err1 := returnBackup(m.configPath); err1 != nil {
			return errors.Join(
				fmt.Errorf("load new config: %w", err),
				fmt.Errorf("restore backup: %w", err1),
			)
		}

		return fmt.Errorf("load new config: %w (previous config restored)", err)
	}

	old := m.current
	if old != nil {
		m.current = nil
		if err := old.Close(); err != nil {
			newInstance.Close()
			m.current = old

			if err := returnBackup(m.configPath); err != nil {
				return fmt.Errorf("restore backup: %w", err)
			}

			return fmt.Errorf("close old: %w", err)
		}
	}

	if err := newInstance.Start(); err != nil {
		closeErr := newInstance.Close()

		restored, restoreErr := m.tryRestoreLocked()
		if restored != nil {
			m.current = restored
		}

		if restoreErr != nil {
			return errors.Join(
				fmt.Errorf("start new instance: %w", err),
				fmt.Errorf("restore old instance: %w", restoreErr),
				closeErr,
			)
		}

		return fmt.Errorf("start new instance: %w (previous instance restored)", err)
	}

	m.current = newInstance

	if err := removeBackup(m.configPath); err != nil {
		return fmt.Errorf("remove backup: %w", err)
	}

	return nil
}

func (m *BoxManager) ApplyConfig(data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := doBackup(m.configPath); err != nil {
		return fmt.Errorf("backup old config: %w", err)
	}

	tmp := m.configPath + ".tmp"

	_, err := os.ReadFile(m.configPath)
	hasExisting := err == nil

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

	if err := os.Rename(tmp, m.configPath); err != nil {
		if rerr := returnBackup(m.configPath); rerr != nil {
			return fmt.Errorf("rename tmp %q: %w (restore backup also failed: %v)", tmp, err, rerr)
		}

		return fmt.Errorf("rename tmp file %q: %w", tmp, err)
	}

	return nil
}

func (m *BoxManager) IsRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.current != nil
}

func (m *BoxManager) tryRestoreLocked() (*box.Box, error) {
	backupPath := m.configPath + ".backup"
	if _, err := os.Stat(backupPath); err != nil {
		return nil, fmt.Errorf("backup %q: %w", backupPath, err)
	}

	inst, err := load(m.ctx, backupPath)
	if err != nil {
		return nil, fmt.Errorf("load %q: %w", backupPath, err)
	}

	if err := inst.Start(); err != nil {
		inst.Close()
		return nil, fmt.Errorf("instance %q: %w", backupPath, err)
	}

	if err := returnBackup(m.configPath); err != nil {
		return inst, fmt.Errorf("backup %q: %w", backupPath, err)
	}

	return inst, nil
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

func doBackup(configPath string) error {
	backup := configPath + ".backup"

	existing, err := os.ReadFile(configPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read config file %q: %w", configPath, err)
	}

	if err := os.WriteFile(backup, existing, 0o600); err != nil {
		return fmt.Errorf("write backup file %q: %w", backup, err)
	}

	return nil
}

func removeBackup(configPath string) error {
	err := os.Remove(configPath + ".backup")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove backup: %w", err)
	}

	return nil
}

func returnBackup(configPath string) error {
	backup := configPath + ".backup"

	if err := os.Rename(backup, configPath); err != nil {
		return fmt.Errorf("return backup config %q to %q: %w", backup, configPath, err)
	}

	return nil
}
