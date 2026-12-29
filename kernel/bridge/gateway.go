// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package bridge

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/erikwang2013/industrial-protocols-go/kernel/transport"
)

// GatewayBridge connects to TCP-based gateway hardware.
type GatewayBridge struct {
	mu      sync.Mutex
	conn    net.Conn
	state   *gatewayState
	addr    string
	running bool
}

type gatewayState struct {
	conn   net.Conn
	closed atomic.Bool
}

// NewGatewayBridge creates a GatewayBridge for the given TCP address.
func NewGatewayBridge(address string) *GatewayBridge {
	return &GatewayBridge{addr: address}
}

// Start dials the TCP gateway and marks the bridge as running.
func (b *GatewayBridge) Start() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.running {
		return errors.New("bridge: gateway already started")
	}
	ctx, cancel := context.WithTimeout(context.Background(), transport.DefaultDialTimeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", b.addr)
	if err != nil {
		return err
	}
	b.conn = conn
	b.state = &gatewayState{conn: conn}
	b.running = true
	return nil
}

// Stop closes the underlying connection. Safe to call twice.
func (b *GatewayBridge) Stop() error {
	b.mu.Lock()
	st := b.state
	b.conn = nil
	b.state = nil
	b.running = false
	b.mu.Unlock()
	if st == nil {
		return nil
	}
	st.closed.Store(true)
	return st.conn.Close()
}

// Transport returns a transport that wraps the TCP connection.
// It returns nil if Start has not been called.
func (b *GatewayBridge) Transport() transport.Transport {
	b.mu.Lock()
	st := b.state
	b.mu.Unlock()
	if st == nil {
		return nil
	}
	return &gatewayTransport{state: st, addr: b.addr}
}

// gatewayTransport adapts a net.Conn to the transport.Transport interface.
type gatewayTransport struct {
	state *gatewayState
	addr  string
}

func (t *gatewayTransport) Read(p []byte) (int, error)  { return t.state.conn.Read(p) }
func (t *gatewayTransport) Write(p []byte) (int, error) { return t.state.conn.Write(p) }

func (t *gatewayTransport) Close() error {
	if t.state.closed.Swap(true) {
		return nil
	}
	return t.state.conn.Close()
}

func (t *gatewayTransport) SetDeadline(deadline time.Time) error {
	return t.state.conn.SetDeadline(deadline)
}

func (t *gatewayTransport) Addr() string { return t.addr }
func (t *gatewayTransport) Alive() bool  { return !t.state.closed.Load() }
