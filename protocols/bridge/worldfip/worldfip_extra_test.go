// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package worldfip

import (
	"bytes"
	"context"
	"encoding/binary"
	"net"
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

func TestCRC16KnownVector(t *testing.T) {
	// Same CRC-16/ARC family as Modbus; check value for "123456789" is 0x4B37.
	if got := kernel.CRC16Modbus([]byte("123456789")); got != 0x4B37 {
		t.Errorf("CRC16Modbus(\"123456789\") = 0x%04X, want 0x4B37", got)
	}
}

func TestEncodeDistinctAddresses(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	a, err := c.Encode(&kernel.Request{Function: "read", Address: "0x1234"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := c.Encode(&kernel.Request{Function: "read", Address: "0x1235"})
	if err != nil {
		t.Fatal(err)
	}
	if binary.BigEndian.Uint16(a[3:5]) == binary.BigEndian.Uint16(b[3:5]) {
		t.Error("distinct addresses produced the same tag")
	}
}

func TestEncodeProduce(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	raw, err := c.Encode(&kernel.Request{
		Function: "produce",
		Data:     []byte{0x01, 0x02},
		Metadata: map[string]any{"tag": float64(0x1234)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if binary.BigEndian.Uint16(raw[0:2]) != worldFIPMagic {
		t.Error("bad magic")
	}
	if raw[2] != worldFIPProduce {
		t.Errorf("op = 0x%02X, want 0x01", raw[2])
	}
	if binary.BigEndian.Uint16(raw[3:5]) != 0x1234 {
		t.Errorf("tag = %04X, want 1234", binary.BigEndian.Uint16(raw[3:5]))
	}
	if binary.BigEndian.Uint16(raw[5:7]) != 2 {
		t.Errorf("length = %d, want 2", binary.BigEndian.Uint16(raw[5:7]))
	}
}

func TestEncodeReadIsConsume(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	raw, err := c.Encode(&kernel.Request{Function: "read"})
	if err != nil {
		t.Fatal(err)
	}
	if raw[2] != worldFIPConsume {
		t.Errorf("op = 0x%02X, want 0x02 (consume)", raw[2])
	}
}

func TestDecodeRoundTrip(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	raw, _ := c.Encode(&kernel.Request{Function: "write", Data: []byte{0xCA, 0xFE}})
	resp, err := c.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(resp.Data, []byte{0xCA, 0xFE}) {
		t.Errorf("data = %v, want [CA FE]", resp.Data)
	}
	if resp.Metadata["operation"] != 1 {
		t.Errorf("operation = %v, want 1", resp.Metadata["operation"])
	}
}

func TestDecodeBadMagic(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	frame := []byte{0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0xAA, 0x00, 0x00, 0x00}
	if _, err := c.Decode(frame); err == nil {
		t.Fatal("expected error for bad magic")
	}
}

func TestDecodeCRCMismatch(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	raw, _ := c.Encode(&kernel.Request{Function: "read"})
	raw[len(raw)-1] ^= 0xFF
	if _, err := c.Decode(raw); err == nil {
		t.Fatal("expected CRC error")
	}
}

func TestDecodeLengthMismatch(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	// Declared length 100, only 1 payload byte.
	frame := []byte{0x57, 0xF1, 0x01, 0x00, 0x00, 0x00, 0x64, 0xAA, 0x00, 0x00, 0x00}
	if _, err := c.Decode(frame); err == nil {
		t.Fatal("expected length mismatch error")
	}
}

func TestDecodeTooShort(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	if _, err := c.Decode([]byte{0x57, 0xF1}); err == nil {
		t.Fatal("expected error for short frame")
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
	resp, err := h(context.Background(), &kernel.Request{Function: "write", Data: []byte{0x01, 0x02}})
	if err != nil {
		t.Fatalf("handler call failed: %v", err)
	}
	if !bytes.Equal(resp.Data, []byte{0x01, 0x02}) {
		t.Errorf("data = % X, want 01 02", resp.Data)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := h(ctx, &kernel.Request{Function: "read"}); err == nil {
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
