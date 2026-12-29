// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package transport

import (
	"context"
	"net"
	"sync"
	"time"
)

// DefaultDialTimeout bounds connection establishment when no explicit timeout is given.
const DefaultDialTimeout = 10 * time.Second

// TCPTransport implements Transport over a TCP connection.
type TCPTransport struct {
	conn   net.Conn
	addr   string
	mu     sync.Mutex
	closed bool
}

// DialTCP opens a TCP connection to address and returns a Transport.
func DialTCP(address string) (*TCPTransport, error) {
	return DialTCPContext(context.Background(), address)
}

// DialTCPContext opens a TCP connection, honoring ctx and a default dial timeout.
func DialTCPContext(ctx context.Context, address string) (*TCPTransport, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, DefaultDialTimeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	return &TCPTransport{conn: conn, addr: address}, nil
}

func (t *TCPTransport) Read(p []byte) (int, error) {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return 0, net.ErrClosed
	}
	t.mu.Unlock()
	return t.conn.Read(p)
}

func (t *TCPTransport) Write(p []byte) (int, error) {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return 0, net.ErrClosed
	}
	t.mu.Unlock()
	return t.conn.Write(p)
}

func (t *TCPTransport) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return nil
	}
	t.closed = true
	return t.conn.Close()
}

// SetDeadline sets read and write deadlines on the underlying connection.
func (t *TCPTransport) SetDeadline(deadline time.Time) error {
	return t.conn.SetDeadline(deadline)
}

func (t *TCPTransport) Addr() string {
	return t.addr
}

func (t *TCPTransport) Alive() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return !t.closed
}
