// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package transport

import (
	"context"
	"net"
	"sync"
	"time"
)

// UDPTransport implements Transport over a UDP connection.
type UDPTransport struct {
	conn   net.Conn
	addr   string
	mu     sync.Mutex
	closed bool
}

// DialUDP opens a UDP connection to address and returns a Transport.
func DialUDP(address string) (*UDPTransport, error) {
	return DialUDPContext(context.Background(), address)
}

// DialUDPContext opens a UDP connection, honoring ctx and a default dial timeout.
func DialUDPContext(ctx context.Context, address string) (*UDPTransport, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, DefaultDialTimeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "udp", address)
	if err != nil {
		return nil, err
	}
	return &UDPTransport{conn: conn, addr: address}, nil
}

func (t *UDPTransport) Read(p []byte) (int, error) {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return 0, net.ErrClosed
	}
	t.mu.Unlock()
	return t.conn.Read(p)
}

func (t *UDPTransport) Write(p []byte) (int, error) {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return 0, net.ErrClosed
	}
	t.mu.Unlock()
	return t.conn.Write(p)
}

func (t *UDPTransport) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return nil
	}
	t.closed = true
	return t.conn.Close()
}

// SetDeadline sets read and write deadlines on the underlying connection.
func (t *UDPTransport) SetDeadline(deadline time.Time) error {
	return t.conn.SetDeadline(deadline)
}

func (t *UDPTransport) Addr() string {
	return t.addr
}

func (t *UDPTransport) Alive() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return !t.closed
}
