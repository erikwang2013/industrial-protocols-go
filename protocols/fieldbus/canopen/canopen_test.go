// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package canopen

import (
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
	"github.com/erikwang2013/industrial-protocols-go/kernel/bridge"
)

func TestProtocolInterface(t *testing.T) {
	p := New()
	if p.Name() != "canopen" {
		t.Errorf("expected canopen, got %s", p.Name())
	}
	if len(p.Variants()) == 0 || p.Variants()[0] != "can" {
		t.Errorf("expected first variant 'can', got %v", p.Variants())
	}
	if p.DefaultPort() != 0 {
		t.Errorf("expected default port 0, got %d", p.DefaultPort())
	}
	c, err := p.NewCodec("can")
	if err != nil {
		t.Fatalf("NewCodec(can) returned error: %v", err)
	}
	if c == nil {
		t.Fatal("NewCodec(can) returned nil codec")
	}
}

func TestProtocolRejectsUnknownVariant(t *testing.T) {
	p := New()
	_, err := p.NewCodec("serial")
	if err == nil {
		t.Error("expected error for unknown variant, got nil")
	}
}

func TestEncodeSDORead(t *testing.T) {
	c, err := New().NewCodec("can")
	if err != nil {
		t.Fatal(err)
	}
	req := &kernel.Request{
		Function: "sdo_read",
		Metadata: map[string]any{
			"index": float64(0x1000),
			"sub":   float64(0),
		},
	}
	data, err := c.Encode(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 16 {
		t.Fatalf("expected 16 bytes, got %d", len(data))
	}
	// First byte of SDO read is 0x40 (initiate domain upload)
	if data[8] != 0x40 {
		t.Errorf("expected SDO read command 0x40, got 0x%02X", data[8])
	}
}

func TestEncodeSDOWrite(t *testing.T) {
	c, err := New().NewCodec("can")
	if err != nil {
		t.Fatal(err)
	}
	req := &kernel.Request{
		Function: "sdo_write",
		Data:     []byte{0x11, 0x22, 0x33, 0x44},
		Metadata: map[string]any{
			"index": float64(0x1000),
			"sub":   float64(0),
		},
	}
	data, err := c.Encode(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 16 {
		t.Fatalf("expected 16 bytes, got %d", len(data))
	}
	// First byte of SDO write expedited (4 bytes) is 0x23
	if data[8] != 0x23 {
		t.Errorf("expected SDO write command 0x23, got 0x%02X", data[8])
	}
}

func TestEncodeNMTStart(t *testing.T) {
	c, err := New().NewCodec("can")
	if err != nil {
		t.Fatal(err)
	}
	data, err := c.Encode(&kernel.Request{Function: "nmt_start"})
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 16 {
		t.Fatalf("expected 16 bytes, got %d", len(data))
	}
	// NMT start: first data byte is 0x01
	if data[8] != 0x01 {
		t.Errorf("expected NMT start 0x01, got 0x%02X", data[8])
	}
}

func TestEncodeNMTStop(t *testing.T) {
	c, err := New().NewCodec("can")
	if err != nil {
		t.Fatal(err)
	}
	data, err := c.Encode(&kernel.Request{Function: "nmt_stop"})
	if err != nil {
		t.Fatal(err)
	}
	if data[8] != 0x02 {
		t.Errorf("expected NMT stop 0x02, got 0x%02X", data[8])
	}
}

func TestEncodeNMTReset(t *testing.T) {
	c, err := New().NewCodec("can")
	if err != nil {
		t.Fatal(err)
	}
	data, err := c.Encode(&kernel.Request{Function: "nmt_reset"})
	if err != nil {
		t.Fatal(err)
	}
	if data[8] != 0x82 {
		t.Errorf("expected NMT reset 0x82, got 0x%02X", data[8])
	}
}

func TestEncodeHeartbeat(t *testing.T) {
	c, err := New().NewCodec("can")
	if err != nil {
		t.Fatal(err)
	}
	data, err := c.Encode(&kernel.Request{Function: "heartbeat"})
	if err != nil {
		t.Fatal(err)
	}
	if data[8] != 0x05 {
		t.Errorf("expected heartbeat state 0x05, got 0x%02X", data[8])
	}
}

func TestEncodeUnknownFunction(t *testing.T) {
	c, err := New().NewCodec("can")
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Encode(&kernel.Request{Function: "bogus"})
	if err == nil {
		t.Error("expected error for unknown function")
	}
}

func TestDecodeBootup(t *testing.T) {
	c, err := New().NewCodec("can")
	if err != nil {
		t.Fatal(err)
	}
	f, err := bridge.MarshalCANFrame(bridge.CANFrame{ID: 0x700 + 1, Data: []byte{0x00}})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Metadata["type"] != "bootup" {
		t.Errorf("expected bootup, got %v", resp.Metadata["type"])
	}
}

func TestDecodeSDOAbort(t *testing.T) {
	c, err := New().NewCodec("can")
	if err != nil {
		t.Fatal(err)
	}
	f, err := bridge.MarshalCANFrame(bridge.CANFrame{
		ID:   0x580 + 1,
		Data: []byte{0x80, 0x10, 0x10, 0x01, 0x00, 0x00, 0x06, 0x06},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Decode(f)
	if err == nil {
		t.Error("expected ProtocolError for SDO abort")
	}
	if pe, ok := err.(*kernel.ProtocolError); ok {
		if pe.Message != "SDO abort" {
			t.Errorf("expected 'SDO abort', got %q", pe.Message)
		}
		if pe.Code != "00000606" {
			t.Errorf("expected abort code 00000606, got %q", pe.Code)
		}
	} else {
		t.Errorf("expected *kernel.ProtocolError, got %T", err)
	}
}

func TestDecodeTooShort(t *testing.T) {
	c, err := New().NewCodec("can")
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Decode([]byte{0x00, 0x01})
	if err == nil {
		t.Error("expected error for short frame")
	}
}

func TestMarshalRoundTrip(t *testing.T) {
	orig := bridge.CANFrame{
		ID:   0x701,
		Data: []byte{0xAB, 0xCD, 0xEF, 0x01},
		Ext:  false,
	}
	buf, err := bridge.MarshalCANFrame(orig)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := bridge.UnmarshalCANFrame(buf)
	if err != nil {
		t.Fatal(err)
	}
	if restored.ID != orig.ID {
		t.Errorf("ID mismatch: %x vs %x", restored.ID, orig.ID)
	}
	if restored.Ext != orig.Ext {
		t.Error("Ext flag mismatch")
	}
	for i := 0; i < 4; i++ {
		if restored.Data[i] != orig.Data[i] {
			t.Errorf("data byte %d mismatch: %x vs %x", i, restored.Data[i], orig.Data[i])
		}
	}
}

func TestMarshalRoundTripExtended(t *testing.T) {
	orig := bridge.CANFrame{
		ID:   0x1FFFFFFF,
		Data: []byte{0xDE, 0xAD, 0xBE, 0xEF},
		Ext:  true,
	}
	buf, err := bridge.MarshalCANFrame(orig)
	if err != nil {
		t.Fatal(err)
	}
	restored, err := bridge.UnmarshalCANFrame(buf)
	if err != nil {
		t.Fatal(err)
	}
	if restored.ID != orig.ID&0x1FFFFFFF {
		t.Errorf("ID mismatch: %x vs %x", restored.ID, orig.ID&0x1FFFFFFF)
	}
	if !restored.Ext {
		t.Error("expected extended frame flag")
	}
}

func TestEncodeSDOWriteLengths(t *testing.T) {
	c, _ := New().NewCodec("can")
	tests := []struct {
		data []byte
		cmd  byte
	}{
		{[]byte{0x11}, 0x2F},
		{[]byte{0x11, 0x22}, 0x2B},
		{[]byte{0x11, 0x22, 0x33}, 0x27},
		{[]byte{0x11, 0x22, 0x33, 0x44}, 0x23},
	}
	for _, tt := range tests {
		raw, err := c.Encode(&kernel.Request{Function: "sdo_write", Data: tt.data})
		if err != nil {
			t.Fatalf("Encode len %d: %v", len(tt.data), err)
		}
		if raw[8] != tt.cmd {
			t.Errorf("len %d cmd = 0x%02X, want 0x%02X", len(tt.data), raw[8], tt.cmd)
		}
		for i, b := range tt.data {
			if raw[12+i] != b {
				t.Errorf("len %d payload byte %d = 0x%02X, want 0x%02X", len(tt.data), i, raw[12+i], b)
			}
		}
	}
	for _, data := range [][]byte{nil, {1, 2, 3, 4, 5}} {
		if _, err := c.Encode(&kernel.Request{Function: "sdo_write", Data: data}); err == nil {
			t.Errorf("expected error for SDO write length %d", len(data))
		}
	}
}

func TestDecodeHeartbeatStates(t *testing.T) {
	c, _ := New().NewCodec("can")
	tests := []struct {
		state byte
		want  string
	}{
		{0x00, "bootup"},
		{0x04, "stopped"},
		{0x05, "operational"},
		{0x7F, "pre-operational"},
		{0x42, "unknown"},
	}
	for _, tt := range tests {
		raw, err := bridge.MarshalCANFrame(bridge.CANFrame{ID: 0x701, Data: []byte{tt.state}})
		if err != nil {
			t.Fatal(err)
		}
		resp, err := c.Decode(raw)
		if err != nil {
			t.Fatalf("state 0x%02X: %v", tt.state, err)
		}
		if resp.Metadata["type"] != tt.want {
			t.Errorf("state 0x%02X type = %v, want %s", tt.state, resp.Metadata["type"], tt.want)
		}
	}
}
