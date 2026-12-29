// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package pci

import (
	"bytes"
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

func TestCodecNilData(t *testing.T) {
	c, _ := New().NewCodec("pci")
	out, err := c.Encode(&kernel.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 4 || !bytes.Equal(out, []byte{0, 0, 0, 0}) {
		t.Errorf("Encode(empty) = %v, want 4-byte zero offset header", out)
	}
	if _, err := c.Decode(nil); err == nil {
		t.Error("Decode(nil) expected error for short frame")
	}
}

func TestNewPCIDriverRejectsInvalidBDF(t *testing.T) {
	for _, bdf := range []string{"../../etc/passwd", "0000:00:1f.3/config/..", "0000:00:1f.8", "not-a-bdf", ""} {
		if _, err := NewPCIDriver(bdf); err == nil {
			t.Errorf("NewPCIDriver(%q) expected error", bdf)
		}
	}
}

func TestCodecPassthroughBytes(t *testing.T) {
	c, _ := New().NewCodec("pci")
	in := []byte{0xAA, 0x55}
	out, err := c.Encode(&kernel.Request{Data: in})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out[4:], in) {
		t.Errorf("Encode payload = %v, want %v", out[4:], in)
	}
	resp, err := c.Decode(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(resp.Data, in) {
		t.Errorf("Decode data = %v, want %v", resp.Data, in)
	}
}
