// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package cclinkie

import (
	"bytes"
	"context"
	"net"
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

func TestExtraCRC16CCITTKnownVector(t *testing.T) {
	// Published CRC-16/CCITT-FALSE check value.
	if got := crc16CCITT([]byte("123456789")); got != 0x29B1 {
		t.Errorf("crc16CCITT(123456789) = 0x%04X, want 0x29B1", got)
	}
}

func TestExtraEncodeWriteLayout(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	raw, err := c.Encode(&kernel.Request{
		Function: "write",
		Data:     []byte{0xAB},
		Metadata: map[string]any{"station": float64(2)},
	})
	if err != nil {
		t.Fatal(err)
	}
	// magic(2) | cmd(1) | station(2) | length(2) | payload(1) | crc(2, BE)
	want := []byte{0xCC, 0x1E, 0x02, 0x00, 0x02, 0x00, 0x01, 0xAB, 0x7F, 0xB3}
	if !bytes.Equal(raw, want) {
		t.Errorf("Encode = % X, want % X", raw, want)
	}
}

func TestExtraEncodeReadDefault(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	raw, err := c.Encode(&kernel.Request{Function: "read"})
	if err != nil {
		t.Fatal(err)
	}
	if raw[2] != cclinkIECmdRead {
		t.Errorf("cmd = 0x%02X, want 0x01", raw[2])
	}
	// Default station 1.
	if raw[3] != 0x00 || raw[4] != 0x01 {
		t.Errorf("station = %02X %02X, want 00 01", raw[3], raw[4])
	}
}

func TestExtraDecodeRoundTrip(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	raw, _ := c.Encode(&kernel.Request{
		Function: "write",
		Data:     []byte{0x01, 0x02},
		Metadata: map[string]any{"station": uint16(7)},
	})
	resp, err := c.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(resp.Data, []byte{0x01, 0x02}) {
		t.Errorf("data = % X, want 01 02", resp.Data)
	}
	if resp.Metadata["station"] != 7 || resp.Metadata["command"] != int(cclinkIECmdWrite) {
		t.Errorf("metadata = %v", resp.Metadata)
	}
}

func TestExtraDecodeErrors(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	if _, err := c.Decode(make([]byte, 8)); err == nil {
		t.Error("expected error for 8-byte frame")
	}
	bad := make([]byte, 9)
	bad[0] = 0xDE
	if _, err := c.Decode(bad); err == nil {
		t.Error("expected error for invalid magic")
	}
	// length = 5 but no payload follows.
	raw, _ := c.Encode(&kernel.Request{Function: "read"})
	raw[5] = 0x00
	raw[6] = 0x05
	if _, err := c.Decode(raw); err == nil {
		t.Error("expected error for data length mismatch")
	}
	// Corrupt CRC.
	raw, _ = c.Encode(&kernel.Request{Function: "read"})
	raw[len(raw)-1] ^= 0xFF
	if _, err := c.Decode(raw); err == nil {
		t.Error("expected error for CRC mismatch")
	}
}

func TestExtraEncodeDataTooLong(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	if _, err := c.Encode(&kernel.Request{Function: "write", Data: make([]byte, 65536)}); err == nil {
		t.Error("expected error for 65536-byte payload")
	}
	raw, err := c.Encode(&kernel.Request{Function: "write", Data: make([]byte, 65535)})
	if err != nil {
		t.Fatalf("65535-byte payload should be accepted: %v", err)
	}
	if got := uint16(raw[5])<<8 | uint16(raw[6]); got != 0xFFFF {
		t.Errorf("length field = 0x%04X, want 0xFFFF", got)
	}
}

func TestExtraStationToUint(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	raw, err := c.Encode(&kernel.Request{
		Function: "read",
		Metadata: map[string]any{"station": int(9)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if raw[3] != 0x00 || raw[4] != 0x09 {
		t.Errorf("station = %02X %02X, want 00 09", raw[3], raw[4])
	}
	for _, bad := range []any{70000, -1, "x"} {
		if _, err := c.Encode(&kernel.Request{
			Function: "read",
			Metadata: map[string]any{"station": bad},
		}); err == nil {
			t.Errorf("expected error for station %v", bad)
		}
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
		_, _ = conn.Write(buf[:n]) // echo the request as a valid response frame
	}()

	h, closeFn, err := ReadyHandler(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if h == nil || closeFn == nil {
		t.Fatal("ReadyHandler returned nil handler or closeFn")
	}
	resp, err := h(context.Background(), &kernel.Request{
		Function: "write",
		Data:     []byte{0x01, 0x02},
	})
	if err != nil {
		t.Fatalf("handler call failed: %v", err)
	}
	if !bytes.Equal(resp.Data, []byte{0x01, 0x02}) {
		t.Errorf("data = % X, want 01 02", resp.Data)
	}

	// Handler with an already-canceled context must fail without I/O.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := h(ctx, &kernel.Request{Function: "read"}); err == nil {
		t.Error("expected error for canceled context")
	}

	// closeFn must be idempotent.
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
