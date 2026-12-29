// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package devicenet

import (
	"bytes"
	"context"
	"errors"
	"net"
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
	"github.com/erikwang2013/industrial-protocols-go/kernel/bridge"
)

func TestExtraOpenFrameLayout(t *testing.T) {
	c, _ := New().NewCodec("can")
	raw, err := c.Encode(&kernel.Request{Function: "open"})
	if err != nil {
		t.Fatal(err)
	}
	f, err := bridge.UnmarshalCANFrame(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !f.Ext {
		t.Error("open frame must use extended addressing")
	}
	// The extended bit is stripped on unmarshal; with macID 0 the Group-3
	// message ID 6 bits are all zero, leaving ID 0.
	if f.ID != 0 {
		t.Errorf("can id = 0x%08X, want 0x00000000", f.ID)
	}
	// Unmasked wire ID keeps the extended bit.
	if raw[3]&0x80 == 0 {
		t.Error("wire ID must have bit 7 of byte 3 set (extended frame)")
	}
	if !bytes.Equal(raw[8:12], []byte{0x4B, 0x03, 0x01, 0x01}) {
		t.Errorf("data = % X, want 4B 03 01 01", raw[8:12])
	}
}

func TestExtraPollPadAndID(t *testing.T) {
	c := &dnCodec{macID: 3}
	raw, err := c.Encode(&kernel.Request{Function: "poll", Data: []byte{0xAA, 0xBB, 0xCC}})
	if err != nil {
		t.Fatal(err)
	}
	f, err := bridge.UnmarshalCANFrame(raw)
	if err != nil {
		t.Fatal(err)
	}
	if f.ID != 0x403 {
		t.Errorf("can id = 0x%X, want 0x403", f.ID)
	}
	if !bytes.Equal(raw[8:12], []byte{0xAA, 0xBB, 0xCC, 0}) {
		t.Errorf("data = % X, want AA BB CC 00", raw[8:12])
	}
}

func TestExtraPollRejectsOversizedData(t *testing.T) {
	c := &dnCodec{macID: 0}
	if _, err := c.Encode(&kernel.Request{Function: "poll", Data: make([]byte, 12)}); err == nil {
		t.Error("expected error for poll payload longer than 8 bytes")
	}
}

func TestExtraGatewayCodecEncode(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	raw, err := c.Encode(&kernel.Request{Function: "read", Data: []byte{0x01, 0x02}})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "read 0102\n" {
		t.Errorf("Encode = %q, want %q", raw, "read 0102\n")
	}
	if _, err := c.Encode(&kernel.Request{Function: "read\n", Address: "1"}); err == nil {
		t.Error("expected error for invalid function token")
	}
	if _, err := c.Encode(&kernel.Request{Function: "read", Address: "1\r\n"}); err == nil {
		t.Error("expected error for invalid address token")
	}
	if _, err := c.Decode([]byte("ERROR: gateway down\n")); err == nil {
		t.Error("expected error for ERROR line")
	}
}

func TestExtraDecodeMetadata(t *testing.T) {
	c, _ := New().NewCodec("can")
	raw, _ := c.Encode(&kernel.Request{Function: "poll", Data: []byte{1}})
	resp, err := c.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Metadata["can_id"] != uint32(0x400) {
		t.Errorf("can_id = %v, want 0x400", resp.Metadata["can_id"])
	}
	if resp.Metadata["ext"] != false {
		t.Errorf("ext = %v, want false", resp.Metadata["ext"])
	}
}

func TestExtraDecodeTooShort(t *testing.T) {
	c, _ := New().NewCodec("can")
	for _, n := range []int{0, 3, 4, 7, 15} {
		if _, err := c.Decode(make([]byte, n)); err == nil {
			t.Errorf("expected error for %d-byte frame", n)
		}
	}
}

func TestExtraReadyHandlerGateway(t *testing.T) {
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
		buf := make([]byte, 256)
		if _, err := conn.Read(buf); err != nil {
			return
		}
		_, _ = conn.Write([]byte("OK 0102\n"))
	}()

	h, closeFn, err := ReadyHandler(func() (bridge.Bridge, kernel.Codec, error) {
		return NewGatewayDriver(ln.Addr().String())
	})
	if err != nil {
		t.Fatal(err)
	}
	if h == nil || closeFn == nil {
		t.Fatal("ReadyHandler returned nil handler or closeFn")
	}
	resp, err := h(context.Background(), &kernel.Request{Function: "poll", Data: []byte{0xAB, 0xCD}})
	if err != nil {
		t.Fatalf("handler call failed: %v", err)
	}
	if string(resp.Data) != "OK 0102\n" {
		t.Errorf("data = %q, want %q", resp.Data, "OK 0102\n")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := h(ctx, &kernel.Request{Function: "poll"}); err == nil {
		t.Error("expected error for canceled context")
	}
	if err := closeFn(); err != nil {
		t.Errorf("first close: %v", err)
	}
	if err := closeFn(); err != nil {
		t.Errorf("second close: %v", err)
	}
}

func TestExtraReadyHandlerDriverErrors(t *testing.T) {
	if h, closeFn, err := ReadyHandler(nil); err == nil || h != nil || closeFn != nil {
		t.Error("expected nil driver error with nil handler/closeFn")
	}
	wantErr := errors.New("boom")
	h, closeFn, err := ReadyHandler(func() (bridge.Bridge, kernel.Codec, error) {
		return nil, nil, wantErr
	})
	if !errors.Is(err, wantErr) || h != nil || closeFn != nil {
		t.Errorf("expected driver error %v, got %v", wantErr, err)
	}
	h, closeFn, err = ReadyHandler(func() (bridge.Bridge, kernel.Codec, error) {
		return nil, &dnCodec{}, nil
	})
	if err == nil || h != nil || closeFn != nil {
		t.Error("expected error for nil bridge with nil handler/closeFn")
	}
}
