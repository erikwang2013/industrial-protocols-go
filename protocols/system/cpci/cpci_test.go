// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package cpci

import (
	"encoding/binary"
	"errors"
	"os"
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

func TestProtocolInterface(t *testing.T) {
	p := New()
	if p.Name() != "cpci" {
		t.Errorf("expected cpci, got %s", p.Name())
	}
	vars := p.Variants()
	if len(vars) == 0 || vars[0] != "cpci" {
		t.Errorf("expected first variant 'cpci', got %v", vars)
	}
	if p.DefaultPort() != 0 {
		t.Errorf("expected default port 0, got %d", p.DefaultPort())
	}
	c, err := p.NewCodec("cpci")
	if err != nil {
		t.Fatalf("NewCodec(cpci) returned error: %v", err)
	}
	if c == nil {
		t.Fatal("NewCodec(cpci) returned nil codec")
	}

	// Verify it implements kernel.Codec
	var _ kernel.Codec = c
}

func TestCodecEncodeRoundTrip(t *testing.T) {
	c := &cpciCodec{}
	original := []byte{0x10, 0x20, 0x30, 0x40, 0x50, 0x60, 0x70, 0x80}

	encoded, err := c.Encode(&kernel.Request{Data: original})
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) != 12 {
		t.Errorf("expected 12 bytes (4-byte offset header + 8 data), got %d", len(encoded))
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
	c := &cpciCodec{}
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

func TestCodecCPCIConfigSpaceAccess(t *testing.T) {
	// CompactPCI config space is 4096 bytes; offset 0x10 addresses the
	// vendor/device ID region after the offset header.
	c := &cpciCodec{}

	configRead := []byte{0x00, 0x00, 0x00, 0x00} // offset 0
	encoded, err := c.Encode(&kernel.Request{
		Function: "read",
		Address:  "0x10",
		Count:    4,
		Data:     configRead,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) != 8 {
		t.Errorf("expected 8 bytes (4-byte header + 4 data), got %d", len(encoded))
	}
	if binary.BigEndian.Uint32(encoded[:4]) != 0x10 {
		t.Errorf("offset header = 0x%X, want 0x10", binary.BigEndian.Uint32(encoded[:4]))
	}
	resp, err := c.Decode(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Address != "0x10" {
		t.Errorf("decoded address = %q, want 0x10", resp.Address)
	}
	for _, addr := range []string{"xyz", "0x1000", "-1"} {
		if _, err := c.Encode(&kernel.Request{Address: addr}); err == nil {
			t.Errorf("expected error for address %q", addr)
		}
	}
}

func TestCPCIDriverInterface(t *testing.T) {
	var d *CPCIDriver
	_ = d // CPCIDriver type exists and compiles
}

func TestNewCPCIDriverMissingDevice(t *testing.T) {
	_, err := NewCPCIDriver("0000:ff:1f.7")
	switch {
	case err == nil:
		t.Skip("device 0000:ff:1f.7 exists on this system")
	case errors.Is(err, os.ErrNotExist):
		t.Skipf("device 0000:ff:1f.7 not present: %v", err)
	case errors.Is(err, os.ErrPermission):
		t.Skipf("insufficient permission to open device: %v", err)
	default:
		t.Fatalf("unexpected error cause: %v", err)
	}
}
