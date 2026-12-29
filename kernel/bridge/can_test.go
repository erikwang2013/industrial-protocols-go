// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

//go:build linux

package bridge

import "testing"

func TestNewCANBridge(t *testing.T) {
	b := NewCANBridge("vcan0")
	if b.iface != "vcan0" {
		t.Errorf("expected vcan0, got %s", b.iface)
	}
	if b.running {
		t.Error("not running before Start()")
	}
}

func TestCANFrame(t *testing.T) {
	f := CANFrame{ID: 0x123, Data: []byte{1, 2, 3}, Ext: true}
	if f.ID != 0x123 {
		t.Errorf("expected 0x123, got 0x%X", f.ID)
	}
}

func TestCANBridge_StopBeforeStart(t *testing.T) {
	b := NewCANBridge("vcan0")
	if err := b.Stop(); err != nil {
		t.Errorf("expected nil error before Start, got %v", err)
	}
}

func TestCANBridge_StartInvalidInterface(t *testing.T) {
	b := NewCANBridge("definitely-not-a-can-iface0")
	if err := b.Start(); err == nil {
		b.Stop()
		t.Fatal("expected error for unknown network interface")
	}
}

func TestCANBridge_TransportBeforeStart(t *testing.T) {
	b := NewCANBridge("vcan0")
	tr := b.Transport()
	if tr == nil {
		t.Fatal("Transport() returned nil")
	}
	if tr.Addr() != "vcan0" {
		t.Errorf("expected addr vcan0, got %s", tr.Addr())
	}
	if tr.Alive() {
		t.Error("transport should not be alive before Start")
	}
}

func TestCANFrameMarshalRoundTrip(t *testing.T) {
	f := CANFrame{ID: 0x1ABCDE, Data: []byte{1, 2, 3, 4, 5, 6, 7, 8}, Ext: true}
	raw, err := MarshalCANFrame(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != CANFrameSize {
		t.Fatalf("frame size = %d, want %d", len(raw), CANFrameSize)
	}
	got, err := UnmarshalCANFrame(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != f.ID || !got.Ext || string(got.Data) != string(f.Data) {
		t.Errorf("round trip mismatch: %+v", got)
	}
	if _, err := MarshalCANFrame(CANFrame{Data: make([]byte, 9)}); err == nil {
		t.Error("payload > 8 bytes must fail")
	}
	if _, err := UnmarshalCANFrame(raw[:10]); err == nil {
		t.Error("short frame must fail")
	}
}
