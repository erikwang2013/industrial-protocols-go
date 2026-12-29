// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package ethernetip

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

func TestEncodeRegisterSessionLayout(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	raw, _ := c.Encode(&kernel.Request{Function: "register_session"})
	if binary.LittleEndian.Uint16(raw[0:2]) != CmdRegisterSession {
		t.Error("wrong command")
	}
	if binary.LittleEndian.Uint16(raw[2:4]) != 4 {
		t.Errorf("length = %d, want 4", binary.LittleEndian.Uint16(raw[2:4]))
	}
	if binary.LittleEndian.Uint32(raw[20:24]) != 0 {
		t.Errorf("header options = %d, want 0", binary.LittleEndian.Uint32(raw[20:24]))
	}
	if len(raw) != 28 {
		t.Fatalf("len = %d, want 28", len(raw))
	}
	// Protocol version 1.0 at bytes 24-28.
	if raw[24] != 0x01 || raw[25] != 0x00 || raw[26] != 0x00 || raw[27] != 0x00 {
		t.Errorf("protocol version = % X, want 01 00 00 00", raw[24:28])
	}
}

func TestEncodeUnregisterSession(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	raw, _ := c.Encode(&kernel.Request{
		Function: "unregister_session",
		Metadata: map[string]any{"session": float64(0xDEADBEEF)},
	})
	if binary.LittleEndian.Uint16(raw[0:2]) != CmdUnRegisterSession {
		t.Error("wrong command")
	}
	if binary.LittleEndian.Uint32(raw[4:8]) != 0xDEADBEEF {
		t.Errorf("session = 0x%08X, want 0xDEADBEEF", binary.LittleEndian.Uint32(raw[4:8]))
	}
	if len(raw) != 24 {
		t.Errorf("len = %d, want 24", len(raw))
	}
}

func TestEncodeReadTagLayout(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	raw, err := c.Encode(&kernel.Request{
		Function: "read_tag",
		Address:  "TAG1",
		Metadata: map[string]any{"session": float64(7)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint16(raw[0:2]) != CmdSendRRData {
		t.Error("wrong command")
	}
	if binary.LittleEndian.Uint32(raw[4:8]) != 7 {
		t.Errorf("session = %d, want 7", binary.LittleEndian.Uint32(raw[4:8]))
	}
	if binary.LittleEndian.Uint16(raw[30:32]) != 2 {
		t.Errorf("item count = %d, want 2", binary.LittleEndian.Uint16(raw[30:32]))
	}
	// Null address item: type 0x0000, length 0.
	if binary.LittleEndian.Uint16(raw[32:34]) != 0x0000 || binary.LittleEndian.Uint16(raw[34:36]) != 0 {
		t.Errorf("null address item = % X", raw[32:36])
	}
	if binary.LittleEndian.Uint16(raw[36:38]) != 0x00B2 {
		t.Errorf("item id = 0x%04X, want 0x00B2", binary.LittleEndian.Uint16(raw[36:38]))
	}
	cipLen := binary.LittleEndian.Uint16(raw[38:40])
	if int(cipLen) != len(raw)-40 {
		t.Errorf("item length = %d, want %d", cipLen, len(raw)-40)
	}
	if binary.LittleEndian.Uint16(raw[2:4]) != uint16(len(raw)-24) {
		t.Errorf("encapsulation length = %d, want %d", binary.LittleEndian.Uint16(raw[2:4]), len(raw)-24)
	}
	// CIP request: service(1) + pathSize(1) + ANSI ext symbolic segment + elements(2).
	cip := raw[40:]
	want := []byte{0x4C, 0x03, 0x91, 0x04, 'T', 'A', 'G', '1', 0x01, 0x00}
	if !bytes.Equal(cip, want) {
		t.Errorf("CIP request = % X, want % X", cip, want)
	}
}

func TestEncodeReadTagInvokeIDIncrements(t *testing.T) {
	codec, _ := New().NewCodec("tcp")
	c := codec.(*enipCodec)
	_, _ = c.Encode(&kernel.Request{Function: "read_tag", Address: "A"})
	_, _ = c.Encode(&kernel.Request{Function: "read_tag", Address: "B"})
	if got := c.invokeID.Load(); got != 2 {
		t.Errorf("invoke id = %d, want 2", got)
	}
}

func TestEncodeUnknownFunction(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	if _, err := c.Encode(&kernel.Request{Function: "bogus"}); err == nil {
		t.Fatal("expected error for unknown function")
	}
}

func TestDecodeTooShort(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	if _, err := c.Decode(make([]byte, 23)); err == nil {
		t.Fatal("expected error for 23-byte frame")
	}
}

func TestDecodeRegisterSessionOK(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	frame := make([]byte, 24)
	binary.LittleEndian.PutUint16(frame[0:2], CmdRegisterSession)
	binary.LittleEndian.PutUint32(frame[4:8], 0x1234)
	binary.LittleEndian.PutUint32(frame[8:12], 0)
	resp, err := c.Decode(frame)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Data != nil {
		t.Errorf("data = %v, want nil for successful register session", resp.Data)
	}
	if resp.Metadata["session"] != uint32(0x1234) {
		t.Errorf("session = %v", resp.Metadata["session"])
	}
}

func TestDecodeErrorStatusIncludesData(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	frame := make([]byte, 26)
	binary.LittleEndian.PutUint16(frame[0:2], CmdSendRRData)
	binary.LittleEndian.PutUint32(frame[8:12], 0x100) // nonzero status
	frame[24] = 0xAB
	resp, err := c.Decode(frame)
	if err == nil {
		t.Fatalf("expected ProtocolError, got resp %+v", resp)
	}
	var pe *kernel.ProtocolError
	if !errors.As(err, &pe) {
		t.Fatalf("err type = %T, want *kernel.ProtocolError", err)
	}
	if pe.Code != "0x00000100" {
		t.Errorf("code = %q, want 0x00000100", pe.Code)
	}
	if len(pe.Raw) != 26 || pe.Raw[24] != 0xAB {
		t.Errorf("raw = % X", pe.Raw)
	}
}

func TestExtraReadTagOddNamePadding(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	raw, err := c.Encode(&kernel.Request{Function: "read_tag", Address: "ABC"})
	if err != nil {
		t.Fatal(err)
	}
	cip := raw[40:]
	want := []byte{0x4C, 0x03, 0x91, 0x03, 'A', 'B', 'C', 0x00, 0x01, 0x00}
	if !bytes.Equal(cip, want) {
		t.Errorf("CIP request = % X, want % X", cip, want)
	}
}

func TestExtraReadTagInvalidName(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	if _, err := c.Encode(&kernel.Request{Function: "read_tag", Address: ""}); err == nil {
		t.Error("expected error for empty tag name")
	}
	long := make([]byte, 256)
	for i := range long {
		long[i] = 'a'
	}
	if _, err := c.Encode(&kernel.Request{Function: "read_tag", Address: string(long)}); err == nil {
		t.Error("expected error for 256-byte tag name")
	}
}

func TestExtraSessionToUint(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	fromU32, err := c.Encode(&kernel.Request{
		Function: "unregister_session",
		Metadata: map[string]any{"session": uint32(0x04030201)},
	})
	if err != nil {
		t.Fatal(err)
	}
	fromF64, err := c.Encode(&kernel.Request{
		Function: "unregister_session",
		Metadata: map[string]any{"session": float64(0x04030201)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(fromU32, fromF64) {
		t.Errorf("uint32 and float64 session encodings differ")
	}
	if _, err := c.Encode(&kernel.Request{
		Function: "unregister_session",
		Metadata: map[string]any{"session": "abc"},
	}); err == nil {
		t.Error("expected error for string session")
	}
	if _, err := c.Encode(&kernel.Request{
		Function: "unregister_session",
		Metadata: map[string]any{"session": uint64(1) << 32},
	}); err == nil {
		t.Error("expected error for session overflow")
	}
}

func TestExtraDecodeTruncatedPayload(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	frame := make([]byte, 26)
	binary.LittleEndian.PutUint16(frame[0:2], CmdSendRRData)
	binary.LittleEndian.PutUint16(frame[2:4], 10) // claims 10 payload bytes
	if _, err := c.Decode(frame); err == nil {
		t.Fatal("expected error for truncated payload")
	}
}

func TestExtraDecodeSendRRDataSuccess(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	payload := []byte{0xDE, 0xAD, 0xBE, 0xEF}
	frame := make([]byte, 24+len(payload))
	binary.LittleEndian.PutUint16(frame[0:2], CmdSendRRData)
	binary.LittleEndian.PutUint16(frame[2:4], uint16(len(payload)))
	binary.LittleEndian.PutUint32(frame[4:8], 0x55)
	copy(frame[24:], payload)
	resp, err := c.Decode(frame)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(resp.Data, payload) {
		t.Errorf("data = % X, want % X", resp.Data, payload)
	}
	if resp.Metadata["session"] != uint32(0x55) || resp.Metadata["command"] != int(CmdSendRRData) {
		t.Errorf("metadata = %v", resp.Metadata)
	}
}
