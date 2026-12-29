// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package transport

import (
	"errors"
	"sync"
	"time"
)

// ReadWriteCloser is the subset of io.ReadWriteCloser needed for a serial port.
type ReadWriteCloser interface {
	Read([]byte) (int, error)
	Write([]byte) (int, error)
	Close() error
}

// SerialTransport implements Transport over a serial connection.
type SerialTransport struct {
	mu     sync.Mutex
	rw     ReadWriteCloser
	addr   string
	closed bool
}

// NewSerial wraps an existing ReadWriteCloser (e.g. a serial port) as a Transport.
func NewSerial(rwc ReadWriteCloser, addr string) (*SerialTransport, error) {
	if rwc == nil {
		return nil, errors.New("transport: nil serial port")
	}
	return &SerialTransport{rw: rwc, addr: addr}, nil
}

func (t *SerialTransport) Read(p []byte) (int, error) {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return 0, errors.New("transport: serial port closed")
	}
	t.mu.Unlock()
	return t.rw.Read(p)
}

func (t *SerialTransport) Write(p []byte) (int, error) {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return 0, errors.New("transport: serial port closed")
	}
	t.mu.Unlock()
	return t.rw.Write(p)
}

func (t *SerialTransport) Close() error {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return nil
	}
	t.closed = true
	t.mu.Unlock()
	return t.rw.Close()
}

// SetDeadline forwards the deadline to the underlying port when supported.
func (t *SerialTransport) SetDeadline(deadline time.Time) error {
	if ds, ok := t.rw.(DeadlineSetter); ok {
		return ds.SetDeadline(deadline)
	}
	return nil
}

func (t *SerialTransport) Addr() string {
	return t.addr
}

func (t *SerialTransport) Alive() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return !t.closed
}
