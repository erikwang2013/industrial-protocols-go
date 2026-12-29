// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package safej1850

import (
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

func TestNewCodecSerial(t *testing.T) {
	c, err := New().NewCodec("serial")
	if err != nil {
		t.Fatalf("NewCodec(serial) returned error: %v", err)
	}
	if c == nil {
		t.Fatal("NewCodec(serial) returned nil codec")
	}
	var _ kernel.Codec = c
}

func TestNewCodecRejectsUnknownVariant(t *testing.T) {
	for _, v := range []string{"", "can", "invalid"} {
		if _, err := New().NewCodec(v); err == nil {
			t.Errorf("NewCodec(%q) expected error", v)
		}
	}
}

func TestDefaultPort(t *testing.T) {
	if New().DefaultPort() != 0 {
		t.Errorf("DefaultPort = %d, want 0", New().DefaultPort())
	}
}

func TestEncodeDecodeMode01(t *testing.T) {
	c, _ := New().NewCodec("serial")
	raw, err := c.Encode(&kernel.Request{
		Function: "mode01",
		Metadata: map[string]any{"pid": float64(0x0C)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 16 {
		t.Fatalf("frame len = %d, want 16", len(raw))
	}
	if raw[8] != 0x02 || raw[9] != 0x01 || raw[10] != 0x0C {
		t.Errorf("frame data = % X, want 02 01 0C ...", raw[8:16])
	}
	resp, err := c.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Metadata["type"] != "physical_request" {
		t.Errorf("type = %v, want physical_request", resp.Metadata["type"])
	}
	if resp.Metadata["pf"] != byte(0xDA) {
		t.Errorf("pf = %v, want 0xDA", resp.Metadata["pf"])
	}
}

func TestEncodeDiagRequestToUint(t *testing.T) {
	c, _ := New().NewCodec("serial")
	raw, err := c.Encode(&kernel.Request{
		Function: "diag_request",
		Metadata: map[string]any{"mode": 0x22, "pid": 0x0C},
	})
	if err != nil {
		t.Fatal(err)
	}
	if raw[9] != 0x22 || raw[10] != 0x0C {
		t.Errorf("payload = % X, want 02 22 0C", raw[8:11])
	}
}

func TestEncodeUnknownFunction(t *testing.T) {
	c, _ := New().NewCodec("serial")
	if _, err := c.Encode(&kernel.Request{Function: "bogus"}); err == nil {
		t.Error("expected error for unknown function")
	}
}

func TestDecodeFunctionalRequest(t *testing.T) {
	c, _ := New().NewCodec("serial")
	raw, err := c.Encode(&kernel.Request{Function: "broadcast", Data: []byte{1}})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Metadata["type"] != "functional_request" {
		t.Errorf("type = %v, want functional_request", resp.Metadata["type"])
	}
	if resp.Metadata["priority"] != byte(6) {
		t.Errorf("priority = %v, want 6", resp.Metadata["priority"])
	}
}

func TestDecodePhysicalResponse(t *testing.T) {
	c, _ := New().NewCodec("serial")
	raw, err := c.Encode(&kernel.Request{Function: "diag_response", Data: []byte{0x41}})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Metadata["type"] != "physical_response" {
		t.Errorf("type = %v, want physical_response", resp.Metadata["type"])
	}
}

func TestDecodeShortFrame(t *testing.T) {
	c, _ := New().NewCodec("serial")
	for _, n := range []int{0, 4, 8, 15} {
		if _, err := c.Decode(make([]byte, n)); err == nil {
			t.Errorf("expected error for %d-byte frame", n)
		}
	}
}

func TestImplementsKernelInterface(t *testing.T) {
	var _ kernel.Protocol = New()
}
