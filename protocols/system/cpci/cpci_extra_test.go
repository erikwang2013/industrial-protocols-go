// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package cpci

import (
	"bytes"
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

func TestNewCodecRejectsUnknownVariant(t *testing.T) {
	for _, v := range []string{"", "bogus", "pci"} {
		if _, err := New().NewCodec(v); err == nil {
			t.Errorf("NewCodec(%q) expected error", v)
		}
	}
}

func TestNewCPCIDriverRejectsInvalidBDF(t *testing.T) {
	for _, bdf := range []string{"../../etc/passwd", "0000:02:00.0/../..", "0000:02:00.9", "bad", ""} {
		if _, err := NewCPCIDriver(bdf); err == nil {
			t.Errorf("NewCPCIDriver(%q) expected error", bdf)
		}
	}
}

func TestCodecPassthroughBytes(t *testing.T) {
	c, _ := New().NewCodec("cpci")
	in := []byte{0x00, 0x01, 0x10, 0xFF}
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

func TestCodecNilData(t *testing.T) {
	c, _ := New().NewCodec("cpci")
	out, err := c.Encode(&kernel.Request{})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 4 || !bytes.Equal(out, []byte{0, 0, 0, 0}) {
		t.Errorf("Encode(empty) = %v, want 4-byte zero offset header", out)
	}
}
