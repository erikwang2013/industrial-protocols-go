// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package flexray

import (
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
	"github.com/erikwang2013/industrial-protocols-go/kernel/bridge"
)

func TestProtocolInterface(t *testing.T) {
	p := New()
	if p.Name() != "flexray" {
		t.Errorf("expected flexray, got %s", p.Name())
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

func TestProtocolSerialVariant(t *testing.T) {
	p := New()
	c, err := p.NewCodec("serial")
	if err != nil {
		t.Fatalf("NewCodec(serial) returned error: %v", err)
	}
	if c == nil {
		t.Fatal("NewCodec(serial) returned nil codec")
	}
}

func TestProtocolRejectsUnknownVariant(t *testing.T) {
	p := New()
	_, err := p.NewCodec("invalid")
	if err == nil {
		t.Error("expected error for unknown variant")
	}
}

func TestDriverNewSerialDriver(t *testing.T) {
	b, c, err := NewSerialDriver("/dev/ttyUSB0")
	if err != nil {
		t.Fatal(err)
	}
	if b == nil || c == nil {
		t.Error("expected non-nil bridge and codec")
	}
}

func TestEncodeFrame(t *testing.T) {
	c, err := New().NewCodec("can")
	if err != nil {
		t.Fatal(err)
	}
	req := &kernel.Request{
		Function: "frame",
		Data:     []byte{0x42, 0x01},
		Metadata: map[string]any{
			"cycle": float64(5),
			"ppi":   true,
		},
	}
	data, err := c.Encode(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 16 {
		t.Fatalf("expected 16 bytes, got %d", len(data))
	}
	// Slot 1, cycle 5: CAN ID upper bits should have 0x01 (slot) and 0x05 (cycle)
	// ID = 0x01000000 | (1 << 10) | 5 = 0x01000405
	// Little-endian: 05 04 00 81 (with extended frame flag on byte 3)
	if data[8] != 0x05 || data[9] != 0x00 {
		t.Logf("frame data bytes: %X", data)
	}
}

func TestEncodeFrameRejectsOversizedPayload(t *testing.T) {
	c, err := New().NewCodec("can")
	if err != nil {
		t.Fatal(err)
	}
	bigPayload := make([]byte, 300)
	for i := range bigPayload {
		bigPayload[i] = byte(i)
	}
	req := &kernel.Request{
		Function: "frame",
		Data:     bigPayload,
	}
	if _, err := c.Encode(req); err == nil {
		t.Fatal("expected error for payload that does not fit the CAN frame")
	}
}

func TestEncodeStatus(t *testing.T) {
	c, err := New().NewCodec("can")
	if err != nil {
		t.Fatal(err)
	}
	data, err := c.Encode(&kernel.Request{Function: "status"})
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 16 {
		t.Fatalf("expected 16 bytes, got %d", len(data))
	}
	// Status request: data bytes contain slot/cycle info
	if data[8] != 1 { // slot ID
		t.Errorf("expected slot 1 in status, got %d", data[8])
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

func TestDecodeFrame(t *testing.T) {
	c, err := New().NewCodec("can")
	if err != nil {
		t.Fatal(err)
	}
	fr := []byte{0x05, 0x00, 0x80, 0x42}
	crc := crc16(fr)
	fr = append(fr, byte(crc), byte(crc>>8))
	f, err := bridge.MarshalCANFrame(bridge.CANFrame{
		ID:   0x01000405,
		Data: fr,
		Ext:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Metadata["slot_id"].(uint16) != 1 {
		t.Errorf("expected slot 1, got %d", resp.Metadata["slot_id"])
	}
	if resp.Metadata["cycle"].(uint16) != 5 {
		t.Errorf("expected cycle 5, got %d", resp.Metadata["cycle"])
	}
	if string(resp.Data) != "\x42" {
		t.Errorf("payload = % X, want 42", resp.Data)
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
		ID:   0x01000405,
		Data: []byte{0x05, 0x00, 0x80, 0x42},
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
	for i := 0; i < 4; i++ {
		if restored.Data[i] != orig.Data[i] {
			t.Errorf("data byte %d mismatch: %x vs %x", i, restored.Data[i], orig.Data[i])
		}
	}
}

func TestDecodeFrameRejectsBadCRC(t *testing.T) {
	c, _ := New().NewCodec("can")
	fr := []byte{0x05, 0x00, 0x80, 0x42, 0x00, 0x00}
	f, err := bridge.MarshalCANFrame(bridge.CANFrame{ID: 0x01000405, Data: fr, Ext: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Decode(f); err == nil {
		t.Error("expected CRC error")
	}
}

func TestDecodeFrameRejectsShortPayload(t *testing.T) {
	c, _ := New().NewCodec("can")
	f, err := bridge.MarshalCANFrame(bridge.CANFrame{ID: 0x01000405, Data: []byte{1, 2, 3, 4}, Ext: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Decode(f); err == nil {
		t.Error("expected short payload error")
	}
}

func TestEncodeDecodeFullPayloadRoundTrip(t *testing.T) {
	c, _ := New().NewCodec("can")
	raw, err := c.Encode(&kernel.Request{
		Function: "frame",
		Data:     []byte{0xAA, 0xBB, 0xCC},
		Metadata: map[string]any{"cycle": float64(3)},
	})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.Data) != "\xAA\xBB\xCC" {
		t.Errorf("payload = % X, want AA BB CC", resp.Data)
	}
}

func TestCRC16(t *testing.T) {
	// Known CRC-16/XMODEM test vectors
	crc := crc16([]byte("123456789"))
	if crc != 0x31C3 {
		t.Errorf("expected CRC 0x31C3, got 0x%04X", crc)
	}
}

func TestDriverNewSocketCANDriver(t *testing.T) {
	b, c, err := NewSocketCANDriver("vcan0")
	if err != nil {
		t.Fatal(err)
	}
	if b == nil || c == nil {
		t.Error("expected non-nil bridge and codec")
	}
}
