// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package hartip

import (
	"encoding/binary"
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

func TestExtraEncodeHeaderLayout(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	raw, err := c.Encode(&kernel.Request{Function: "read_unique_id"})
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 13 {
		t.Fatalf("len = %d, want 13 (8 header + 5 HART payload)", len(raw))
	}
	if raw[0] != 1 {
		t.Errorf("version = %d, want 1", raw[0])
	}
	if raw[1] != 0 {
		t.Errorf("message type = %d, want 0 (request)", raw[1])
	}
	if got := binary.BigEndian.Uint16(raw[6:8]); got != 5 {
		t.Errorf("length = %d, want 5", got)
	}
	// HART payload begins at offset 8 with the delimiter.
	if raw[8] != 0x02 || raw[9] != 0x80 || raw[10] != 0x00 {
		t.Errorf("hart payload = % X, want 02 80 00", raw[8:11])
	}
}

func TestExtraEncodeCommand3(t *testing.T) {
	c, _ := New().NewCodec("udp")
	raw, err := c.Encode(&kernel.Request{Function: "read_dynamic_variables"})
	if err != nil {
		t.Fatal(err)
	}
	if raw[10] != 3 { // header(8) + delimiter(1) + address(1)
		t.Errorf("hart cmd = %d, want 3", raw[10])
	}
}

func TestExtraDecodeRoundTrip(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	raw, _ := c.Encode(&kernel.Request{Function: "read_unique_id"})
	raw[1] = 1 // response
	resp, err := c.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Metadata["command"] != 0 {
		t.Errorf("command = %v, want 0", resp.Metadata["command"])
	}
	if resp.Metadata["long_frame"] != false {
		t.Errorf("long_frame = %v, want false", resp.Metadata["long_frame"])
	}
	if resp.Metadata["msg_id"] != uint16(1) || resp.Metadata["seq"] != uint16(1) {
		t.Errorf("msg_id/seq = %v/%v, want 1/1", resp.Metadata["msg_id"], resp.Metadata["seq"])
	}
	if resp.Metadata["version"] != 1 || resp.Metadata["msg_type"] != 1 {
		t.Errorf("version/msg_type = %v/%v, want 1/1", resp.Metadata["version"], resp.Metadata["msg_type"])
	}
}

func TestExtraMsgIDSeqIncrement(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	raw1, err := c.Encode(&kernel.Request{Function: "read_unique_id"})
	if err != nil {
		t.Fatal(err)
	}
	raw2, err := c.Encode(&kernel.Request{Function: "read_unique_id"})
	if err != nil {
		t.Fatal(err)
	}
	if id := binary.BigEndian.Uint16(raw1[2:4]); id != 1 {
		t.Errorf("msgID1 = %d, want 1", id)
	}
	if seq := binary.BigEndian.Uint16(raw1[4:6]); seq != 1 {
		t.Errorf("seq1 = %d, want 1", seq)
	}
	if id := binary.BigEndian.Uint16(raw2[2:4]); id != 2 {
		t.Errorf("msgID2 = %d, want 2", id)
	}
	if seq := binary.BigEndian.Uint16(raw2[4:6]); seq != 2 {
		t.Errorf("seq2 = %d, want 2", seq)
	}
}

func TestExtraDecodeRejectsRequestAndBadVersion(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	raw, _ := c.Encode(&kernel.Request{Function: "read_unique_id"})
	// msgType 0 (request) is not a response.
	if _, err := c.Decode(raw); err == nil {
		t.Error("expected error for request message type")
	}
	// Bad version.
	bad := append([]byte(nil), raw...)
	bad[0] = 2
	bad[1] = 1
	if _, err := c.Decode(bad); err == nil {
		t.Error("expected error for unsupported version")
	}
	// Bad msgType value.
	bad = append([]byte(nil), raw...)
	bad[1] = 3
	if _, err := c.Decode(bad); err == nil {
		t.Error("expected error for unexpected message type")
	}
}

func TestExtraDecodeTooShort(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	if _, err := c.Decode(make([]byte, 7)); err == nil {
		t.Fatal("expected error for 7-byte frame")
	}
}

func TestExtraDecodeLengthMismatch(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	// Length field says 10 but only 5 bytes follow the header.
	frame := []byte{0x01, 0x01, 0, 0, 0, 0, 0x00, 0x0A, 0x02, 0x80, 0x00, 0x00, 0x82}
	if _, err := c.Decode(frame); err == nil {
		t.Fatal("expected error for length mismatch")
	}
}
