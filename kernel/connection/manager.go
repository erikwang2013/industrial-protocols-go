// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package connection

import (
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
	"github.com/erikwang2013/industrial-protocols-go/kernel/transport"
)

// ErrManagerClosed 表示连接管理器已关闭。
var ErrManagerClosed = errors.New("connection: manager closed")

// ConnectionManager 管理设备连接的生命周期。
// 支持三种策略：Lazy（按需连接）、Eager（注册时连接）、Pooled（连接池复用）。
type ConnectionManager struct {
	configs  map[string]*DeviceConfig
	pools    map[string]*ConnPool
	open     map[*simpleTransport]struct{}
	strategy ConnStrategy
	closed   bool
	mu       sync.RWMutex
}

// NewManager 创建连接管理器。strategy 为 nil 时默认使用 LazyStrategy。
func NewManager(strategy ConnStrategy) *ConnectionManager {
	if strategy == nil {
		strategy = &LazyStrategy{}
	}
	return &ConnectionManager{
		configs:  make(map[string]*DeviceConfig),
		pools:    make(map[string]*ConnPool),
		open:     make(map[*simpleTransport]struct{}),
		strategy: strategy,
	}
}

// Register 注册一个设备配置。
func (m *ConnectionManager) Register(cfg *DeviceConfig) error {
	if cfg == nil || cfg.Name == "" {
		return fmt.Errorf("connection: device name required")
	}
	cc := *cfg
	if cc.Network == "" {
		cc.Network = "tcp"
	}
	if cc.Timeout == 0 {
		cc.Timeout = 5 * time.Second
	}
	if ps, ok := m.strategy.(*PooledStrategy); ok {
		if cc.Pool == nil {
			if ps.DefaultPoolSize > 0 {
				cc.Pool = &PoolConfig{MaxSize: ps.DefaultPoolSize}
			}
		} else if cc.Pool.MaxSize <= 0 && ps.DefaultPoolSize > 0 {
			poolCopy := *cc.Pool
			poolCopy.MaxSize = ps.DefaultPoolSize
			cc.Pool = &poolCopy
		}
	}
	if cc.Pool != nil {
		poolCopy := *cc.Pool
		cc.Pool = &poolCopy
	}

	m.mu.RLock()
	_, dup := m.configs[cc.Name]
	closed := m.closed
	m.mu.RUnlock()
	if closed {
		return ErrManagerClosed
	}
	if dup {
		return fmt.Errorf("connection: device %q already registered", cc.Name)
	}

	// Dial eagerly outside the manager lock so a slow device cannot block others.
	if _, ok := m.strategy.(*EagerStrategy); ok {
		conn, err := m.strategy.Dial(cc.Network, cc.Addr, cc.Timeout)
		if err != nil {
			return fmt.Errorf("connection: eager dial %q: %w", cc.Name, err)
		}
		conn.Close()
	}

	var pool *ConnPool
	if cc.Pool != nil && cc.Pool.MaxSize > 0 {
		deviceAddr := cc.Addr
		deviceNetwork := cc.Network
		deviceTimeout := cc.Timeout
		pool = NewConnPool(func() (net.Conn, error) {
			return m.strategy.Dial(deviceNetwork, deviceAddr, deviceTimeout)
		}, cc.Pool.MaxSize, cc.Pool.IdleTimeout)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		if pool != nil {
			pool.Close()
		}
		return ErrManagerClosed
	}
	if _, ok := m.configs[cc.Name]; ok {
		if pool != nil {
			pool.Close()
		}
		return fmt.Errorf("connection: device %q already registered", cc.Name)
	}
	m.configs[cc.Name] = &cc
	if pool != nil {
		m.pools[cc.Name] = pool
	}
	return nil
}

// Acquire 获取一个就绪的 Transport。池化策略时从连接池获取，其他策略时新建连接。
func (m *ConnectionManager) Acquire(name string) (transport.Transport, error) {
	m.mu.RLock()
	cfg := m.configs[name]
	pool := m.pools[name]
	closed := m.closed
	m.mu.RUnlock()
	if closed {
		return nil, ErrManagerClosed
	}
	if cfg == nil {
		return nil, fmt.Errorf("connection: unknown device %q", name)
	}

	if pool != nil {
		conn, err := pool.Get()
		if err != nil {
			return nil, fmt.Errorf("connection: pool acquire %q: %w", name, err)
		}
		return &poolTransport{conn: conn, pool: pool, addr: cfg.Addr}, nil
	}

	conn, err := m.strategy.Dial(cfg.Network, cfg.Addr, cfg.Timeout)
	if err != nil {
		return nil, fmt.Errorf("connection: dial %q: %w", name, err)
	}
	st := &simpleTransport{conn: conn, addr: cfg.Addr}
	st.alive.Store(true)
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		st.Close()
		return nil, ErrManagerClosed
	}
	m.open[st] = struct{}{}
	m.mu.Unlock()
	return st, nil
}

// Release 归还 Transport。池化策略时放回池中，其他策略时关闭连接。
func (m *ConnectionManager) Release(t transport.Transport) {
	if t == nil {
		return
	}
	if pt, ok := t.(*poolTransport); ok {
		pt.release()
		return
	}
	if st, ok := t.(*simpleTransport); ok {
		m.mu.Lock()
		delete(m.open, st)
		m.mu.Unlock()
	}
	t.Close()
}

// Health 健康检查，返回设备的健康状态和延迟。
func (m *ConnectionManager) Health(name string) HealthStatus {
	start := time.Now()
	tr, err := m.Acquire(name)
	if err != nil {
		return HealthStatus{Healthy: false}
	}
	defer m.Release(tr)
	return HealthStatus{Healthy: true, LatencyMs: float64(time.Since(start).Microseconds()) / 1000.0}
}

// Shutdown 关闭所有连接池和未归还的连接。
func (m *ConnectionManager) Shutdown() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	pools := make([]*ConnPool, 0, len(m.pools))
	for _, pool := range m.pools {
		pools = append(pools, pool)
	}
	open := make([]*simpleTransport, 0, len(m.open))
	for st := range m.open {
		open = append(open, st)
	}
	m.open = make(map[*simpleTransport]struct{})
	m.mu.Unlock()
	for _, pool := range pools {
		pool.Close()
	}
	for _, st := range open {
		st.Close()
	}
}

type poolTransport struct {
	conn     net.Conn
	pool     *ConnPool
	addr     string
	mu       sync.Mutex
	released bool
	broken   bool
}

func (t *poolTransport) current() (net.Conn, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.released || t.broken || t.conn == nil {
		return nil, kernel.ErrTransportClosed
	}
	return t.conn, nil
}

func (t *poolTransport) Read(p []byte) (int, error) {
	c, err := t.current()
	if err != nil {
		return 0, err
	}
	n, err := c.Read(p)
	if err != nil {
		t.mu.Lock()
		t.broken = true
		t.mu.Unlock()
	}
	return n, err
}

func (t *poolTransport) Write(p []byte) (int, error) {
	c, err := t.current()
	if err != nil {
		return 0, err
	}
	n, err := c.Write(p)
	if err != nil {
		t.mu.Lock()
		t.broken = true
		t.mu.Unlock()
	}
	return n, err
}

func (t *poolTransport) SetDeadline(deadline time.Time) error {
	c, err := t.current()
	if err != nil {
		return err
	}
	return c.SetDeadline(deadline)
}

func (t *poolTransport) release() {
	t.mu.Lock()
	if t.released {
		t.mu.Unlock()
		return
	}
	t.released = true
	c := t.conn
	broken := t.broken
	t.conn = nil
	t.mu.Unlock()
	if c == nil {
		return
	}
	if broken {
		t.pool.Discard(c)
	} else {
		t.pool.Put(c)
	}
}

func (t *poolTransport) Close() error { t.release(); return nil }

func (t *poolTransport) Addr() string { return t.addr }

func (t *poolTransport) Alive() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.conn != nil && !t.released && !t.broken
}

type simpleTransport struct {
	conn  net.Conn
	addr  string
	alive atomic.Bool
	mu    sync.Mutex
}

func (t *simpleTransport) Read(p []byte) (int, error) {
	t.mu.Lock()
	closed := !t.alive.Load()
	t.mu.Unlock()
	if closed {
		return 0, kernel.ErrTransportClosed
	}
	return t.conn.Read(p)
}

func (t *simpleTransport) Write(p []byte) (int, error) {
	t.mu.Lock()
	closed := !t.alive.Load()
	t.mu.Unlock()
	if closed {
		return 0, kernel.ErrTransportClosed
	}
	return t.conn.Write(p)
}

func (t *simpleTransport) SetDeadline(deadline time.Time) error {
	t.mu.Lock()
	closed := !t.alive.Load()
	conn := t.conn
	t.mu.Unlock()
	if closed {
		return kernel.ErrTransportClosed
	}
	return conn.SetDeadline(deadline)
}

func (t *simpleTransport) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.alive.Swap(false) {
		return nil
	}
	return t.conn.Close()
}

func (t *simpleTransport) Addr() string { return t.addr }

func (t *simpleTransport) Alive() bool { return t.alive.Load() }
