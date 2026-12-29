// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package sercos1

import (
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

func TestParseHexVectors(t *testing.T) {
	tests := []struct {
		in   string
		want []byte
	}{
		{"1234", []byte{0x12, 0x34}},
		{"0x1234", []byte{0x12, 0x34}},
		{"12 34", []byte{0x12, 0x34}},
	}
	for _, tt := range tests {
		got, err := kernel.ParseHex(tt.in)
		if err != nil {
			t.Errorf("parseHex(%q) error: %v", tt.in, err)
			continue
		}
		if string(got) != string(tt.want) {
			t.Errorf("parseHex(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestParseHexEmpty(t *testing.T) {
	if _, err := kernel.ParseHex(""); err == nil {
		t.Error("expected error for empty input")
	}
}

func TestParseHexInvalid(t *testing.T) {
	if _, err := kernel.ParseHex("XY"); err == nil {
		t.Error("expected error for invalid hex")
	}
	if _, err := kernel.ParseHex("1"); err == nil {
		t.Error("expected error for odd-length hex")
	}
}

func TestEncodeRejectsTokenInjection(t *testing.T) {
	c, _ := New().NewCodec("fiber")
	if _, err := c.Encode(&kernel.Request{Function: "read", Address: "0\r\nstatus"}); err == nil {
		t.Error("expected error for invalid address token")
	}
	if _, err := c.Encode(&kernel.Request{Function: "status\n"}); err == nil {
		t.Error("expected error for invalid function token")
	}
}

func TestDecodeErrorLine(t *testing.T) {
	c, _ := New().NewCodec("fiber")
	if _, err := c.Decode([]byte("ERROR: timeout")); err == nil {
		t.Error("expected error for ERROR line")
	}
}

func TestEncodeReadDefaultsFiber(t *testing.T) {
	c, _ := New().NewCodec("fiber")
	raw, err := c.Encode(&kernel.Request{Function: "read"})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "read 0x0000 1\n" {
		t.Errorf("Encode = %q", raw)
	}
}

func TestDecodeDriveMetadata(t *testing.T) {
	c, _ := New().NewCodec("fiber")
	resp, err := c.Decode([]byte("DRIVE: 2"))
	if err != nil {
		t.Fatal(err)
	}
	if resp.Metadata["state"] != "DRIVE: 2" {
		t.Errorf("state = %v", resp.Metadata["state"])
	}
}
