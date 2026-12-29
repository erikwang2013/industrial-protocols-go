// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package vme

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

func TestProtocolInterface(t *testing.T) {
	p := New()
	if p.Name() != "vme" {
		t.Errorf("expected vme, got %s", p.Name())
	}
	vars := p.Variants()
	if len(vars) == 0 || vars[0] != "vme" {
		t.Errorf("expected first variant 'vme', got %v", vars)
	}
	if p.DefaultPort() != 0 {
		t.Errorf("expected default port 0, got %d", p.DefaultPort())
	}
	c, err := p.NewCodec("vme")
	if err != nil {
		t.Fatalf("NewCodec(vme) returned error: %v", err)
	}
	if c == nil {
		t.Fatal("NewCodec(vme) returned nil codec")
	}

	// Verify it implements kernel.Codec
	var _ kernel.Codec = c
}

func TestCodecEncodeRoundTrip(t *testing.T) {
	c := &vmeCodec{}
	original := []byte{0xAA, 0xBB, 0xCC, 0xDD}

	encoded, err := c.Encode(&kernel.Request{Data: original})
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) != 8 {
		t.Errorf("expected 8 bytes (4-byte address header + 4 data), got %d", len(encoded))
	}

	decoded, err := c.Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if len(decoded.Data) != len(original) {
		t.Errorf("expected %d bytes, got %d", len(original), len(decoded.Data))
	}
	for i := range original {
		if decoded.Data[i] != original[i] {
			t.Errorf("byte %d: expected %02x, got %02x", i, original[i], decoded.Data[i])
		}
	}
}

func TestCodecDecodeEmpty(t *testing.T) {
	c := &vmeCodec{}
	if _, err := c.Decode([]byte{}); err == nil {
		t.Fatal("expected error for empty frame")
	}
	resp, err := c.Decode([]byte{0, 0, 0, 0})
	if err != nil {
		t.Fatal(err)
	}
	if resp == nil {
		t.Fatal("expected non-nil response")
	}
	if len(resp.Data) != 0 {
		t.Errorf("expected empty data, got %v", resp.Data)
	}
}

func TestCodecPreservesVMEAddressing(t *testing.T) {
	// VME supports A16, A24, A32 addressing modes.
	// The codec frames the A32 bus address ahead of the payload.
	c := &vmeCodec{}
	payload := []byte{
		0x01,       // address modifier (A24 supervisory data)
		0x00, 0x10, // address high
		0x00, 0x00, // address low
		0xDE, 0xAD, 0xBE, 0xEF, // data
	}
	encoded, err := c.Encode(&kernel.Request{
		Function: "read",
		Address:  "0x00100000",
		Data:     payload,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) != 13 {
		t.Fatalf("expected 13 bytes (4-byte address header + 9 data), got %d", len(encoded))
	}
	if binary.BigEndian.Uint32(encoded[:4]) != 0x00100000 {
		t.Errorf("address header = 0x%X, want 0x00100000", binary.BigEndian.Uint32(encoded[:4]))
	}
	if !bytes.Equal(encoded[4:], payload) {
		t.Errorf("payload = % X, want % X", encoded[4:], payload)
	}
	resp, err := c.Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Address != "0x100000" {
		t.Errorf("decoded address = %q, want 0x100000", resp.Address)
	}
	if !bytes.Equal(resp.Data, payload) {
		t.Errorf("decoded data = % X, want % X", resp.Data, payload)
	}
}

func TestCodecRejectsInvalidAddress(t *testing.T) {
	c := &vmeCodec{}
	for _, addr := range []string{"xyz", "0x", "0x100000000", "-1"} {
		if _, err := c.Encode(&kernel.Request{Address: addr}); err == nil {
			t.Errorf("expected error for address %q", addr)
		}
	}
	if _, err := c.Encode(&kernel.Request{Address: "0xFFFFFFFC", Data: make([]byte, 5)}); err == nil {
		t.Error("expected error for address range overflow")
	}
	if _, err := c.Encode(&kernel.Request{Address: "0xFFFFFFFC", Data: make([]byte, 4)}); err != nil {
		t.Errorf("range ending at 2^32 should encode, got %v", err)
	}
}

func TestVMEDriverInterface(t *testing.T) {
	var d *VMEDriver
	_ = d // VMEDriver type exists and compiles
}

func TestNewVMEDriverRejectsSlotOutOfRange(t *testing.T) {
	for _, slot := range []int{-1, 21, 99} {
		if _, err := NewVMEDriver(slot); err == nil {
			t.Errorf("NewVMEDriver(%d) expected range error", slot)
		}
	}
}

func TestNewVMEDriverMissingDevice(t *testing.T) {
	_, err := NewVMEDriver(0)
	switch {
	case err == nil:
		t.Skip("VME slot 0 exists on this system")
	case errors.Is(err, os.ErrNotExist), errors.Is(err, os.ErrPermission):
		t.Skipf("VME slot 0 unavailable: %v", err)
	default:
		t.Fatalf("unexpected error cause: %v", err)
	}
}
