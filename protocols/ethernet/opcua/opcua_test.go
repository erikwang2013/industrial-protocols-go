// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package opcua

import (
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

func TestProtocolInterface(t *testing.T) {
	p := New()
	if p.Name() != "opcua" {
		t.Errorf("expected opcua, got %s", p.Name())
	}
	if p.DefaultPort() != 4840 {
		t.Errorf("expected 4840, got %d", p.DefaultPort())
	}
}

func TestEncodeHello(t *testing.T) {
	c, _ := New().NewCodec("binary")
	req := &kernel.Request{Function: "hel", Metadata: map[string]any{"endpoint": "opc.tcp://192.168.1.1:4840"}}
	data, err := c.Encode(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 32 {
		t.Errorf("HELLO frame too short: %d bytes", len(data))
	}
	if string(data[:3]) != "HEL" {
		t.Errorf("expected HEL, got %s", string(data[:3]))
	}
}

func TestEncodeOpenSecureChannel(t *testing.T) {
	c, _ := New().NewCodec("binary")
	req := &kernel.Request{Function: "open_secure_channel"}
	data, err := c.Encode(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 8 {
		t.Errorf("OPN frame too short: %d bytes", len(data))
	}
	if string(data[:3]) != "OPN" {
		t.Errorf("expected OPN, got %s", string(data[:3]))
	}
}

func TestDecodeAck(t *testing.T) {
	c, _ := New().NewCodec("binary")
	ack := make([]byte, 28)
	copy(ack, "ACK")
	ack[3] = 'F'
	ack[4] = 28 // message size at offset 4
	resp, err := c.Decode(ack)
	if err != nil {
		t.Fatal(err)
	}
	fn, ok := resp.Metadata["function"].(string)
	if !ok || fn != "ack" {
		t.Errorf("expected ack, got %v", resp.Metadata["function"])
	}
}

func TestDecodeOpenResponse(t *testing.T) {
	c, _ := New().NewCodec("binary")
	raw, err := c.Encode(&kernel.Request{Function: "open_secure_channel"})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	fn, ok := resp.Metadata["function"].(string)
	if !ok || fn != "open_response" {
		t.Errorf("expected open_response, got %v", resp.Metadata["function"])
	}
	if got := resp.Metadata["security_policy_uri"]; got != securityPolicyNone {
		t.Errorf("policy uri = %v, want %s", got, securityPolicyNone)
	}
	if got := resp.Metadata["secure_channel_id"]; got != uint32(0) {
		t.Errorf("secure channel id = %v, want 0", got)
	}
	if got := resp.Metadata["sequence_number"]; got != uint32(1) {
		t.Errorf("sequence number = %v, want 1", got)
	}
	if string(resp.Data[:4]) != "OPNF" {
		t.Errorf("data type = %q", resp.Data[:4])
	}
}

func TestUnknownFunction(t *testing.T) {
	c, _ := New().NewCodec("binary")
	_, err := c.Encode(&kernel.Request{Function: "unknown"})
	if err == nil {
		t.Error("expected error for unknown function")
	}
}
