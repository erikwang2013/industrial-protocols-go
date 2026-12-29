// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package iolink

import (
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

func TestExtraEncodeWithData(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	raw, err := c.Encode(&kernel.Request{
		Function: "iowrite",
		Address:  "1/2",
		Data:     []byte{0x0A, 0x0B},
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "iowrite 1/2 0A0B\r\n" {
		t.Errorf("Encode = %q, want %q", raw, "iowrite 1/2 0A0B\r\n")
	}
}

func TestExtraEncodeWithoutData(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	raw, err := c.Encode(&kernel.Request{Function: "ioread", Address: "3/0"})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "ioread 3/0\r\n" {
		t.Errorf("Encode = %q, want %q", raw, "ioread 3/0\r\n")
	}
}

func TestExtraDecodePassthrough(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	in := []byte("OK")
	resp, err := c.Decode(in)
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.Data) != string(in) {
		t.Errorf("data = %q, want %q", resp.Data, in)
	}
}

func TestExtraEncodeRejectsTokenInjection(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	if _, err := c.Encode(&kernel.Request{Function: "iowrite", Address: "1/2\r\nioread 3/0", Data: []byte{1}}); err == nil {
		t.Error("expected error for invalid address token")
	}
	if _, err := c.Encode(&kernel.Request{Function: "ioread\n", Address: "3/0"}); err == nil {
		t.Error("expected error for invalid function token")
	}
}

func TestExtraDecodeErrorLine(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	if _, err := c.Decode([]byte("ERROR: port short")); err == nil {
		t.Error("expected error for ERROR line")
	}
}
