// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package asinterface

import (
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

func TestExtraEncodeWithData(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	raw, err := c.Encode(&kernel.Request{
		Function: "aout",
		Address:  "1",
		Data:     []byte{0x0A, 0x0B},
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "aout 1 0A0B\r\n" {
		t.Errorf("Encode = %q, want %q", raw, "aout 1 0A0B\r\n")
	}
}

func TestExtraEncodeWithoutData(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	raw, err := c.Encode(&kernel.Request{Function: "status", Address: "3"})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "status 3\r\n" {
		t.Errorf("Encode = %q, want %q", raw, "status 3\r\n")
	}
}

func TestExtraDecodePassthrough(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	in := []byte("OK: 01")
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
	if _, err := c.Encode(&kernel.Request{Function: "aout", Address: "1\r\nstatus 0"}); err == nil {
		t.Error("expected error for invalid address token")
	}
	if _, err := c.Encode(&kernel.Request{Function: "status\n", Address: "1"}); err == nil {
		t.Error("expected error for invalid function token")
	}
}

func TestExtraDecodeErrorLine(t *testing.T) {
	c, _ := New().NewCodec("gateway")
	if _, err := c.Decode([]byte("ERROR: slave missing")); err == nil {
		t.Error("expected error for ERROR line")
	}
}
