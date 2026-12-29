// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package pci

import (
	"encoding/binary"
	"errors"
	"os"
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

func TestProtocolInterface(t *testing.T) {
	p := New()
	if p.Name() != "pci" {
		t.Errorf("expected pci, got %s", p.Name())
	}
	vars := p.Variants()
	if len(vars) == 0 || vars[0] != "pci" {
		t.Errorf("expected first variant 'pci', got %v", vars)
	}
	if p.DefaultPort() != 0 {
		t.Errorf("expected default port 0, got %d", p.DefaultPort())
	}
	c, err := p.NewCodec("pci")
	if err != nil {
		t.Fatalf("NewCodec(pci) returned error: %v", err)
	}
	if c == nil {
		t.Fatal("NewCodec(pci) returned nil codec")
	}

	// Verify it implements kernel.Codec
	var _ kernel.Codec = c
}

func TestCodecEncodeRoundTrip(t *testing.T) {
	c := &pciCodec{}
	original := []byte{0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77}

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
	c := &pciCodec{}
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

func TestCodecEncodePreservesData(t *testing.T) {
	c := &pciCodec{}
	payload := make([]byte, 256)
	for i := range payload {
		payload[i] = byte(i)
	}
	encoded, err := c.Encode(&kernel.Request{Function: "config_read", Data: payload})
	if err != nil {
		t.Fatal(err)
	}
	if len(encoded) != 260 {
		t.Errorf("expected 260 bytes (4-byte header + 256 data), got %d", len(encoded))
	}
}

func TestCodecAddressOffset(t *testing.T) {
	c := &pciCodec{}
	encoded, err := c.Encode(&kernel.Request{Address: "0x10", Data: []byte{0xAA, 0x55}})
	if err != nil {
		t.Fatal(err)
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
	for _, addr := range []string{"xyz", "0x1000", "4096", "-1"} {
		if _, err := c.Encode(&kernel.Request{Address: addr}); err == nil {
			t.Errorf("expected error for address %q", addr)
		}
	}
	if _, err := c.Encode(&kernel.Request{Address: "0xFFF", Data: []byte{1, 2}}); err == nil {
		t.Error("expected error for range exceeding 4096 bytes")
	}
}

func TestProtocolRejectsUnknownVariant(t *testing.T) {
	p := New()
	for _, v := range []string{"", "pcie", "any"} {
		if _, err := p.NewCodec(v); err == nil {
			t.Errorf("NewCodec(%q) should error", v)
		}
	}
	if _, err := p.NewCodec("pci"); err != nil {
		t.Errorf("NewCodec(pci) returned error: %v", err)
	}
}

func TestPCIDriverInterface(t *testing.T) {
	var d *PCIDriver
	_ = d // PCIDriver type exists and compiles
}

func TestNewPCIDriverMissingDevice(t *testing.T) {
	// A non-existent BDF should produce an error or be skipped when the
	// device/permission prevents opening it on this system.
	_, err := NewPCIDriver("0000:ff:1f.7")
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
