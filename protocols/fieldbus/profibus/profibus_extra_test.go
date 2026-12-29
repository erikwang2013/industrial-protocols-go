// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package profibus

import (
	"context"
	"net"
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

func TestExtraEncode(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	raw, err := c.Encode(&kernel.Request{Function: "read", Address: "5"})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "read 5\r\n" {
		t.Errorf("Encode = %q, want %q", raw, "read 5\r\n")
	}
}

func TestExtraEncodeIncludesData(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	raw, err := c.Encode(&kernel.Request{Function: "write", Address: "3", Data: []byte{0xAB}})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "write 3 AB\r\n" {
		t.Errorf("Encode = %q, want %q", raw, "write 3 AB\r\n")
	}
}

func TestExtraEncodeRejectsTokenInjection(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	if _, err := c.Encode(&kernel.Request{Function: "read", Address: "5\r\nwrite 1"}); err == nil {
		t.Error("expected error for invalid address token")
	}
	if _, err := c.Encode(&kernel.Request{Function: "read\n", Address: "5"}); err == nil {
		t.Error("expected error for invalid function token")
	}
}

func TestExtraDecodeErrorLine(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	if _, err := c.Decode([]byte("ERROR: bus fault")); err == nil {
		t.Error("expected error for ERROR line")
	}
}

func TestExtraDecodePassthrough(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	in := []byte("OK: 00 01")
	resp, err := c.Decode(in)
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.Data) != string(in) {
		t.Errorf("data = %q, want %q", resp.Data, in)
	}
}

func TestExtraReadyHandler(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		buf := make([]byte, 4096)
		n, err := conn.Read(buf)
		if err != nil {
			return
		}
		_, _ = conn.Write(buf[:n])
	}()

	h, closeFn, err := ReadyHandler(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if h == nil || closeFn == nil {
		t.Fatal("ReadyHandler returned nil handler or closeFn")
	}
	resp, err := h(context.Background(), &kernel.Request{Function: "read", Address: "5"})
	if err != nil {
		t.Fatalf("handler call failed: %v", err)
	}
	if string(resp.Data) != "read 5\r\n" {
		t.Errorf("data = %q, want %q", resp.Data, "read 5\r\n")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := h(ctx, &kernel.Request{Function: "read", Address: "5"}); err == nil {
		t.Error("expected error for canceled context")
	}
	if err := closeFn(); err != nil {
		t.Errorf("first close: %v", err)
	}
	if err := closeFn(); err != nil {
		t.Errorf("second close: %v", err)
	}
}

func TestExtraReadyHandlerBadAddress(t *testing.T) {
	h, closeFn, err := ReadyHandler("bad-address")
	if err == nil {
		t.Error("expected dial error for invalid address")
	}
	if h != nil || closeFn != nil {
		t.Error("expected nil handler and closeFn on start failure")
	}
}
