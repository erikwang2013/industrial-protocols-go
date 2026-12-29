// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package canopen

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
	"github.com/erikwang2013/industrial-protocols-go/kernel/bridge"
)

func mustUnmarshal(t *testing.T, raw []byte) bridge.CANFrame {
	t.Helper()
	f, err := bridge.UnmarshalCANFrame(raw)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestExtraSDOReadDefaults(t *testing.T) {
	c, _ := New().NewCodec("can")
	raw, err := c.Encode(&kernel.Request{Function: "sdo_read"})
	if err != nil {
		t.Fatal(err)
	}
	f := mustUnmarshal(t, raw)
	if f.ID != 0x601 {
		t.Errorf("can id = 0x%X, want 0x601", f.ID)
	}
	if f.Data[0] != 0x40 {
		t.Errorf("ccs = 0x%02X, want 0x40", f.Data[0])
	}
	// Default index 0x1000 little-endian, sub-index 0.
	if idx := binary.LittleEndian.Uint16(f.Data[1:3]); idx != 0x1000 {
		t.Errorf("index = 0x%04X, want 0x1000", idx)
	}
	if f.Data[3] != 0 {
		t.Errorf("sub = %d, want 0", f.Data[3])
	}
}

func TestExtraSDOReadMetadata(t *testing.T) {
	c, _ := New().NewCodec("can")
	raw, err := c.Encode(&kernel.Request{
		Function: "sdo_read",
		Metadata: map[string]any{"index": float64(0x1017), "sub": float64(1)},
	})
	if err != nil {
		t.Fatal(err)
	}
	f := mustUnmarshal(t, raw)
	if idx := binary.LittleEndian.Uint16(f.Data[1:3]); idx != 0x1017 {
		t.Errorf("index = 0x%04X, want 0x1017", idx)
	}
	if f.Data[3] != 1 {
		t.Errorf("sub = %d, want 1", f.Data[3])
	}
}

func TestExtraSDOWriteLayout(t *testing.T) {
	c, _ := New().NewCodec("can")
	raw, err := c.Encode(&kernel.Request{Function: "sdo_write", Data: []byte{0x11, 0x22, 0x33, 0x44}})
	if err != nil {
		t.Fatal(err)
	}
	f := mustUnmarshal(t, raw)
	if f.Data[0] != 0x23 {
		t.Errorf("cs = 0x%02X, want 0x23", f.Data[0])
	}
	if !bytes.Equal(f.Data[1:4], []byte{0x00, 0x10, 0x00}) {
		t.Errorf("index/sub = % X, want 00 10 00 (default 0x1000 sub 0)", f.Data[1:4])
	}
	if !bytes.Equal(f.Data[4:8], []byte{0x11, 0x22, 0x33, 0x44}) {
		t.Errorf("payload = % X, want 11 22 33 44", f.Data[4:8])
	}
	if !bytes.Equal(raw[8:16], []byte{0x23, 0x00, 0x10, 0x00, 0x11, 0x22, 0x33, 0x44}) {
		t.Errorf("wire data = % X, want 23 00 10 00 11 22 33 44", raw[8:16])
	}
}

func TestExtraSDOWriteOversizeRejected(t *testing.T) {
	c, _ := New().NewCodec("can")
	_, err := c.Encode(&kernel.Request{Function: "sdo_write", Data: []byte{1, 2, 3, 4, 5, 6}})
	if err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Errorf("expected unsupported length error, got %v", err)
	}
}

func TestExtraNMTCommandCodes(t *testing.T) {
	c, _ := New().NewCodec("can")
	tests := []struct {
		fn   string
		want byte
	}{
		{"nmt_start", 0x01},
		{"nmt_stop", 0x02},
		{"nmt_reset", 0x82},
	}
	for _, tt := range tests {
		raw, err := c.Encode(&kernel.Request{Function: tt.fn})
		if err != nil {
			t.Fatalf("Encode(%q) error: %v", tt.fn, err)
		}
		f := mustUnmarshal(t, raw)
		if f.ID != 0x000 {
			t.Errorf("nmt can id = 0x%X, want 0x000", f.ID)
		}
		if f.Data[0] != tt.want || f.Data[1] != 1 {
			t.Errorf("nmt data = % X, want %02X 01", f.Data, tt.want)
		}
	}
}

func TestExtraHeartbeatFrame(t *testing.T) {
	c, _ := New().NewCodec("can")
	raw, err := c.Encode(&kernel.Request{Function: "heartbeat"})
	if err != nil {
		t.Fatal(err)
	}
	f := mustUnmarshal(t, raw)
	if f.ID != 0x701 {
		t.Errorf("can id = 0x%X, want 0x701", f.ID)
	}
	if f.Data[0] != 0x05 {
		t.Errorf("state = 0x%02X, want 0x05 (operational)", f.Data[0])
	}
}

func TestExtraDecodeShortFrame(t *testing.T) {
	c, _ := New().NewCodec("can")
	for _, n := range []int{0, 4, 7, 8, 15} {
		if _, err := c.Decode(make([]byte, n)); err == nil {
			t.Fatalf("expected parse error for %d-byte frame", n)
		}
	}
}

func TestExtraDecodeSDOAbort(t *testing.T) {
	c, _ := New().NewCodec("can")
	f := bridge.CANFrame{ID: 0x601, Data: []byte{0x80, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00}}
	raw, err := bridge.MarshalCANFrame(f)
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Decode(raw)
	if err == nil {
		t.Fatal("expected SDO abort error")
	}
	var pe *kernel.ProtocolError
	if !errors.As(err, &pe) {
		t.Fatalf("expected ProtocolError, got %T", err)
	}
	if pe.Message != "SDO abort" {
		t.Errorf("message = %q, want SDO abort", pe.Message)
	}
	if pe.Code != "00000000" {
		t.Errorf("code = %q, want 00000000", pe.Code)
	}
}

func TestExtraDecodeBootupMetadata(t *testing.T) {
	c, _ := New().NewCodec("can")
	f := bridge.CANFrame{ID: 0x701, Data: []byte{0x05}}
	raw, err := bridge.MarshalCANFrame(f)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Metadata["type"] != "operational" {
		t.Errorf("type = %v, want operational", resp.Metadata["type"])
	}
	if resp.Metadata["can_id"] != uint32(0x701) {
		t.Errorf("can_id = %v", resp.Metadata["can_id"])
	}
}

func TestExtraSDOReadIntMetadata(t *testing.T) {
	c, _ := New().NewCodec("can")
	raw, err := c.Encode(&kernel.Request{
		Function: "sdo_read",
		Metadata: map[string]any{"index": 0x1017, "sub": 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	f := mustUnmarshal(t, raw)
	if idx := binary.LittleEndian.Uint16(f.Data[1:3]); idx != 0x1017 {
		t.Errorf("index = 0x%04X, want 0x1017", idx)
	}
	if f.Data[3] != 2 {
		t.Errorf("sub = %d, want 2", f.Data[3])
	}
}

func TestReadyHandlerBadInterface(t *testing.T) {
	h, closeFn, err := ReadyHandler("no-such-can0", 1)
	if err == nil {
		t.Skip("interface unexpectedly exists")
	}
	if h != nil || closeFn != nil {
		t.Error("expected nil handler and closeFn on start failure")
	}
}
