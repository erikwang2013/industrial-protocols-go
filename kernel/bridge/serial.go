// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package bridge

import (
	"errors"
	"io"
	"sync"

	"github.com/erikwang2013/industrial-protocols-go/kernel/transport"
)

// SerialBridge is a Bridge implementation for serial port (UART/RS-232/RS-485) communication.
type SerialBridge struct {
	rw      io.ReadWriteCloser
	tr      *transport.SerialTransport
	dev     string
	baud    int
	mu      sync.Mutex
	running bool
}

// NewSerialBridge creates a new SerialBridge for the given device and baud rate.
func NewSerialBridge(dev string, baud int) *SerialBridge {
	return &SerialBridge{dev: dev, baud: baud}
}

// Start marks the bridge as running. The actual port must be opened externally
// and injected via SetPort before Start is called.
func (b *SerialBridge) Start() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.rw == nil {
		return errors.New("bridge: serial port not set")
	}
	b.running = true
	return nil
}

// Stop marks the bridge as stopped and closes the underlying port if open.
func (b *SerialBridge) Stop() error {
	b.mu.Lock()
	tr := b.tr
	rw := b.rw
	b.tr = nil
	b.rw = nil
	b.running = false
	b.mu.Unlock()
	if tr != nil {
		return tr.Close()
	}
	if rw != nil {
		return rw.Close()
	}
	return nil
}

// Transport returns a transport.Transport backed by the serial port I/O.
// Returns nil if no port has been set.
func (b *SerialBridge) Transport() transport.Transport {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.rw == nil {
		return nil
	}
	if b.tr == nil {
		tr, err := transport.NewSerial(b.rw, b.dev)
		if err != nil {
			return nil
		}
		b.tr = tr
	}
	return b.tr
}

// SetPort injects an io.ReadWriteCloser that represents the open serial port.
func (b *SerialBridge) SetPort(rw io.ReadWriteCloser) {
	b.mu.Lock()
	b.rw = rw
	b.tr = nil
	b.mu.Unlock()
}
