// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package config

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/erikwang2013/industrial-protocols-go/kernel/connection"
	"gopkg.in/yaml.v3"
)

const maxConfigSize = 1 << 20 // 1 MiB

type configFile struct {
	Devices map[string]deviceYAML `yaml:"devices"`
}

type poolYAML struct {
	MaxSize     int    `yaml:"max_size"`
	IdleTimeout string `yaml:"idle_timeout"`
}

type deviceYAML struct {
	Name    string    `yaml:"name"`
	Network string    `yaml:"network"`
	Addr    string    `yaml:"addr"`
	Timeout string    `yaml:"timeout"`
	Pool    *poolYAML `yaml:"pool,omitempty"`
}

// ConfigRepository 设备配置仓库。从 YAML/JSON 文件加载设备连接参数。
type ConfigRepository struct {
	devices map[string]*connection.DeviceConfig
}

var allowedNetworks = map[string]bool{
	"": true, "tcp": true, "tcp4": true, "tcp6": true,
	"udp": true, "udp4": true, "udp6": true,
}

// Load 从文件路径加载配置。
func Load(path string) (*ConfigRepository, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxConfigSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxConfigSize {
		return nil, fmt.Errorf("config: %s exceeds %d bytes", path, maxConfigSize)
	}
	var cf configFile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&cf); err != nil && err != io.EOF {
		return nil, err
	}
	repo := &ConfigRepository{devices: make(map[string]*connection.DeviceConfig)}
	for key, dy := range cf.Devices {
		name := dy.Name
		if name == "" {
			name = key
		}
		if _, exists := repo.devices[name]; exists {
			return nil, fmt.Errorf("config: duplicate device name %q", name)
		}
		if !allowedNetworks[dy.Network] {
			return nil, fmt.Errorf("config: unsupported network %q for device %q", dy.Network, name)
		}
		dc := &connection.DeviceConfig{
			Name: name, Network: dy.Network, Addr: dy.Addr,
		}
		if dy.Timeout != "" {
			d, err := time.ParseDuration(dy.Timeout)
			if err != nil {
				return nil, err
			}
			if d <= 0 {
				return nil, fmt.Errorf("config: timeout must be positive for device %q", name)
			}
			dc.Timeout = d
		}
		if dy.Pool != nil {
			idleTimeout := 60 * time.Second
			if dy.Pool.IdleTimeout != "" {
				var err2 error
				idleTimeout, err2 = time.ParseDuration(dy.Pool.IdleTimeout)
				if err2 != nil {
					return nil, fmt.Errorf("config: invalid idle_timeout for device %q: %w", key, err2)
				}
			}
			if dy.Pool.MaxSize < 0 || idleTimeout < 0 {
				return nil, fmt.Errorf("config: invalid pool settings for device %q", name)
			}
			dc.Pool = &connection.PoolConfig{
				MaxSize: dy.Pool.MaxSize, IdleTimeout: idleTimeout,
			}
		}
		repo.devices[name] = dc
	}
	return repo, nil
}

// Get 按名称查找设备配置，返回副本。
func (r *ConfigRepository) Get(name string) (*connection.DeviceConfig, bool) {
	cfg, ok := r.devices[name]
	if !ok {
		return nil, false
	}
	return cloneConfig(cfg), true
}

// All 返回所有设备配置的副本。
func (r *ConfigRepository) All() map[string]*connection.DeviceConfig {
	result := make(map[string]*connection.DeviceConfig, len(r.devices))
	for k, v := range r.devices {
		result[k] = cloneConfig(v)
	}
	return result
}

func cloneConfig(v *connection.DeviceConfig) *connection.DeviceConfig {
	c := *v
	if v.Pool != nil {
		p := *v.Pool
		c.Pool = &p
	}
	return &c
}
