// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package transport

import (
	"errors"
	"io"
	"reflect"
	"sync"
	"time"
)

// PipeTransport wraps io.ReadCloser and io.WriteCloser as a Transport.
// It is used for in-process connections, e.g. bridging to sub-process stdin/stdout.
type PipeTransport struct {
	r      io.ReadCloser
	w      io.WriteCloser
	addr   string
	mu     sync.Mutex
	closed bool
}

// NewPipeTransport creates a PipeTransport from a reader, writer, and address label.
func NewPipeTransport(r io.ReadCloser, w io.WriteCloser, addr string) *PipeTransport {
	return &PipeTransport{r: r, w: w, addr: addr}
}

func (t *PipeTransport) Read(p []byte) (int, error) {
	t.mu.Lock()
	closed := t.closed
	t.mu.Unlock()
	if closed {
		return 0, io.ErrClosedPipe
	}
	return t.r.Read(p)
}

func (t *PipeTransport) Write(p []byte) (int, error) {
	t.mu.Lock()
	closed := t.closed
	t.mu.Unlock()
	if closed {
		return 0, io.ErrClosedPipe
	}
	return t.w.Write(p)
}

func (t *PipeTransport) Close() error {
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return nil
	}
	t.closed = true
	t.mu.Unlock()
	err := t.r.Close()
	if !sameCloser(t.r, t.w) {
		err = errors.Join(err, t.w.Close())
	}
	return err
}

// sameCloser reports whether a and b refer to the same underlying object, so
// a serial port or *os.File passed as both reader and writer is closed once.
func sameCloser(a, b io.Closer) bool {
	va, vb := reflect.ValueOf(a), reflect.ValueOf(b)
	if !va.IsValid() || !vb.IsValid() || va.Type() != vb.Type() {
		return false
	}
	switch va.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan, reflect.UnsafePointer:
		return va.Pointer() == vb.Pointer()
	}
	if va.Type().Comparable() {
		return a == b
	}
	return false
}

// SetDeadline forwards the deadline to the underlying reader/writer when supported.
func (t *PipeTransport) SetDeadline(deadline time.Time) error {
	if ds, ok := t.r.(DeadlineSetter); ok {
		return ds.SetDeadline(deadline)
	}
	if ds, ok := t.w.(DeadlineSetter); ok {
		return ds.SetDeadline(deadline)
	}
	return nil
}

func (t *PipeTransport) Addr() string { return t.addr }

func (t *PipeTransport) Alive() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return !t.closed && t.r != nil && t.w != nil
}
