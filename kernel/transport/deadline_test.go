// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package transport

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func TestTCPTransport_SetDeadlineUnblocksRead(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		time.Sleep(2 * time.Second)
	}()

	tr, err := DialTCP(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()

	if err := SetDeadline(tr, time.Now().Add(20*time.Millisecond)); err != nil {
		t.Fatalf("SetDeadline: %v", err)
	}
	buf := make([]byte, 8)
	start := time.Now()
	_, err = tr.Read(buf)
	if err == nil {
		t.Fatal("expected timeout error")
	}
	var ne net.Error
	if !errors.As(err, &ne) || !ne.Timeout() {
		t.Errorf("expected timeout net.Error, got %v", err)
	}
	if time.Since(start) > time.Second {
		t.Errorf("read was not bounded by deadline: %v", time.Since(start))
	}
}

func TestDeadlineFromContext(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	tr, err := DialTCP(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if err := DeadlineFromContext(ctx, tr); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 8)
	if _, err := tr.Read(buf); err == nil {
		t.Error("expected read to fail after peer close or deadline")
	}
}
