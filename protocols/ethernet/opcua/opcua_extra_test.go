// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package opcua

import (
	"encoding/binary"
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

func TestExtraHELMessageSizeAtOffset4(t *testing.T) {
	c, _ := New().NewCodec("binary")
	raw, err := c.Encode(&kernel.Request{Function: "hel"})
	if err != nil {
		t.Fatal(err)
	}
	if got := binary.LittleEndian.Uint32(raw[4:8]); got != uint32(len(raw)) {
		t.Errorf("message size at offset 4 = %d, want %d", got, len(raw))
	}
}

func TestExtraHELDefaultLayout(t *testing.T) {
	c, _ := New().NewCodec("binary")
	raw, err := c.Encode(&kernel.Request{Function: "hel"})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw[:4]) != "HELF" {
		t.Errorf("type = %q, want HELF", raw[:4])
	}
	// Size field at offset 4 is asserted by TestExtraHELMessageSizeAtOffset4;
	// bytes 8:12 hold the protocol version (0).
	if got := binary.LittleEndian.Uint32(raw[8:12]); got != 0 {
		t.Errorf("protocol version at offset 8 = %d, want 0", got)
	}
	const endpoint = "opc.tcp://localhost:4840"
	if len(raw) != 36+len(endpoint) {
		t.Fatalf("len = %d, want %d", len(raw), 36+len(endpoint))
	}
	if string(raw[36:]) != endpoint {
		t.Errorf("endpoint = %q, want %q", raw[36:], endpoint)
	}
}

func TestExtraHELCustomEndpoint(t *testing.T) {
	c, _ := New().NewCodec("binary")
	raw, err := c.Encode(&kernel.Request{
		Function: "hel",
		Metadata: map[string]any{"endpoint": "opc.tcp://server:4840"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw[36:]) != "opc.tcp://server:4840" {
		t.Errorf("endpoint = %q", raw[36:])
	}
}

func TestExtraOPNLayout(t *testing.T) {
	c, _ := New().NewCodec("binary")
	raw, err := c.Encode(&kernel.Request{Function: "open_secure_channel"})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw[:4]) != "OPNF" {
		t.Fatalf("type = %q, want OPNF", raw[:4])
	}
	if got := binary.LittleEndian.Uint32(raw[4:8]); got != uint32(len(raw)) {
		t.Errorf("size = %d, want %d", got, len(raw))
	}
	if got := binary.LittleEndian.Uint32(raw[8:12]); got != 0 {
		t.Errorf("secure channel id = %d, want 0", got)
	}
	// AsymmetricSecurityHeader.
	policyLen := binary.LittleEndian.Uint32(raw[12:16])
	if int(policyLen) != len(securityPolicyNone) {
		t.Fatalf("policy length = %d, want %d", policyLen, len(securityPolicyNone))
	}
	pos := 16 + int(policyLen)
	if got := string(raw[16:pos]); got != securityPolicyNone {
		t.Errorf("policy = %q", got)
	}
	if binary.LittleEndian.Uint32(raw[pos:pos+4]) != 0xFFFFFFFF ||
		binary.LittleEndian.Uint32(raw[pos+4:pos+8]) != 0xFFFFFFFF {
		t.Errorf("cert/thumbprint must be null (-1)")
	}
	pos += 8
	// SequenceHeader.
	if binary.LittleEndian.Uint32(raw[pos:pos+4]) != 1 || binary.LittleEndian.Uint32(raw[pos+4:pos+8]) != 1 {
		t.Errorf("sequence header = % X", raw[pos:pos+8])
	}
	pos += 8
	// OpenSecureChannelRequest TypeId i=446, FourByte encoding.
	if got := raw[pos : pos+4]; got[0] != 0x01 || got[1] != 0x00 || got[2] != 0xBE || got[3] != 0x01 {
		t.Errorf("type id = % X, want 01 00 BE 01", got)
	}
	pos += 4
	// RequestHeader (29 bytes): null authToken, timestamp, handle, diag,
	// null auditEntryId, timeoutHint, null additionalHeader.
	reqHdr := raw[pos : pos+29]
	if reqHdr[0] != 0x00 || reqHdr[1] != 0x00 {
		t.Errorf("authToken = % X, want null NodeId", reqHdr[:2])
	}
	if binary.LittleEndian.Uint32(reqHdr[18:22]) != 0xFFFFFFFF {
		t.Errorf("auditEntryId = % X, want null", reqHdr[18:22])
	}
	if reqHdr[26] != 0x00 || reqHdr[27] != 0x00 || reqHdr[28] != 0x00 {
		t.Errorf("additionalHeader = % X, want null ExtensionObject", reqHdr[26:29])
	}
	pos += 29
	// OpenSecureChannelRequest body.
	body := raw[pos:]
	if binary.LittleEndian.Uint32(body[0:4]) != 0 ||
		binary.LittleEndian.Uint32(body[4:8]) != 0 ||
		binary.LittleEndian.Uint32(body[8:12]) != 1 ||
		binary.LittleEndian.Uint32(body[12:16]) != 0xFFFFFFFF ||
		binary.LittleEndian.Uint32(body[16:20]) != 3600000 {
		t.Errorf("request body = % X", body)
	}
	if len(raw) != 132 {
		t.Errorf("len = %d, want 132", len(raw))
	}
}

func TestExtraOPNSequenceIncrements(t *testing.T) {
	c, _ := New().NewCodec("binary")
	raw1, _ := c.Encode(&kernel.Request{Function: "open_secure_channel"})
	raw2, _ := c.Encode(&kernel.Request{Function: "open_secure_channel"})
	s1 := binary.LittleEndian.Uint32(raw1[71:75])
	s2 := binary.LittleEndian.Uint32(raw2[71:75])
	if s1 != 1 || s2 != 2 {
		t.Errorf("sequence numbers = %d, %d; want 1, 2", s1, s2)
	}
}

func TestExtraDecodeOPNInvalid(t *testing.T) {
	c, _ := New().NewCodec("binary")
	// Size larger than frame.
	raw, err := c.Encode(&kernel.Request{Function: "open_secure_channel"})
	if err != nil {
		t.Fatal(err)
	}
	bad := append([]byte(nil), raw...)
	binary.LittleEndian.PutUint32(bad[4:8], uint32(len(bad)+1))
	if _, err := c.Decode(bad); err == nil {
		t.Error("expected error for size > frame length")
	}
	// Size below 8.
	bad = append([]byte(nil), raw[:8]...)
	binary.LittleEndian.PutUint32(bad[4:8], 4)
	if _, err := c.Decode(bad); err == nil {
		t.Error("expected error for size < 8")
	}
	// Truncated OPN body (valid size header but no security header).
	short := append([]byte(nil), raw[:12]...)
	binary.LittleEndian.PutUint32(short[4:8], 12)
	if _, err := c.Decode(short); err == nil {
		t.Error("expected error for OPN missing security header")
	}
}

func TestExtraDecodeTooShort(t *testing.T) {
	c, _ := New().NewCodec("binary")
	if _, err := c.Decode([]byte{0x41, 0x43, 0x4B}); err == nil {
		t.Fatal("expected error for 3-byte frame")
	}
}

func TestExtraDecodeUnknownMessageType(t *testing.T) {
	c, _ := New().NewCodec("binary")
	resp, err := c.Decode([]byte("XYZ01234567"))
	if err != nil {
		t.Fatal(err)
	}
	if string(resp.Data) != "XYZ01234567" {
		t.Errorf("data = %q, want passthrough", resp.Data)
	}
}
