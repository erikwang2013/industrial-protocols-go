// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package mqtt

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

func TestExtraRemainingLengthEncoding(t *testing.T) {
	tests := []struct {
		n    int
		want []byte
	}{
		{0, []byte{0x00}},
		{127, []byte{0x7F}},
		{128, []byte{0x80, 0x01}},
		{16383, []byte{0xFF, 0x7F}},
		{16384, []byte{0x80, 0x80, 0x01}},
		{2097151, []byte{0xFF, 0xFF, 0x7F}},
	}
	for _, tt := range tests {
		var buf bytes.Buffer
		encodeRemainingLength(&buf, tt.n)
		if !bytes.Equal(buf.Bytes(), tt.want) {
			t.Errorf("encodeRemainingLength(%d) = % X, want % X", tt.n, buf.Bytes(), tt.want)
		}
		got, n := decodeRemainingLength(buf.Bytes())
		if got != tt.n || n != len(tt.want) {
			t.Errorf("decodeRemainingLength(% X) = (%d, %d), want (%d, %d)", buf.Bytes(), got, n, tt.n, len(tt.want))
		}
	}
}

func TestExtraDecodePublishTruncatedTopic(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	// Remaining length 7 declares topic length 5 but only 2 bytes follow.
	frame := []byte{0x30, 0x07, 0x00, 0x05, 't', 'o'}
	if _, err := c.Decode(frame); err == nil {
		t.Fatal("expected error for truncated topic")
	}
}

func TestExtraDecodePublishTooShortForTopicLength(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	frame := []byte{0x30, 0x03, 0x00}
	if _, err := c.Decode(frame); err == nil {
		t.Fatal("expected error for frame shorter than topic length field")
	}
}

func TestExtraDecodePublishMultiByteLength(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	// Remaining length 128 (multi-byte): topic "ab" (4 bytes incl. length) + 124 payload bytes.
	frame := []byte{0x30, 0x80, 0x01, 0x00, 0x02, 'a', 'b'}
	frame = append(frame, bytes.Repeat([]byte{0x01}, 124)...)
	resp, err := c.Decode(frame)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Address != "ab" {
		t.Errorf("topic = %q, want ab", resp.Address)
	}
	if len(resp.Data) != 124 {
		t.Fatalf("payload len = %d, want 124", len(resp.Data))
	}
	for i, b := range resp.Data {
		if b != 0x01 {
			t.Fatalf("payload[%d] = %d, want 1", i, b)
		}
	}
	// Truncated payload for a multi-byte remaining length must error.
	short := []byte{0x30, 0x80, 0x01, 0x00, 0x02, 'a', 'b', 0x01}
	if _, err := c.Decode(short); err == nil {
		t.Fatal("expected error for truncated multi-byte publish")
	}
}

func TestExtraDecodePublishQoS1AndTrailingBytes(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	// QoS 1 publish: packet identifier 0x1234 sits between topic and payload.
	qos1 := []byte{0x32, 0x0B, 0x00, 0x03, 'a', '/', 'b', 0x12, 0x34, 1, 2, 3, 4}
	resp, err := c.Decode(qos1)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Address != "a/b" {
		t.Errorf("topic = %q, want a/b", resp.Address)
	}
	if !bytes.Equal(resp.Data, []byte{1, 2, 3, 4}) {
		t.Errorf("payload = % X, want 01 02 03 04", resp.Data)
	}
	if resp.Metadata["qos"] != 1 || resp.Metadata["packet_id"] != uint16(0x1234) {
		t.Errorf("metadata = %v", resp.Metadata)
	}
	// Trailing bytes beyond the remaining length are ignored.
	coalesced := []byte{0x30, 0x07, 0x00, 0x01, 'a', 1, 2, 3, 4, 9, 9}
	resp, err = c.Decode(coalesced)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Address != "a" || !bytes.Equal(resp.Data, []byte{1, 2, 3, 4}) {
		t.Errorf("topic=%q data=% X, want a / 01 02 03 04", resp.Address, resp.Data)
	}
	// QoS 1 frame missing the 2-byte packet identifier must error.
	badQoS1 := []byte{0x32, 0x03, 0x00, 0x01, 'a'}
	if _, err := c.Decode(badQoS1); err == nil {
		t.Fatal("expected error for QoS1 frame missing packet id")
	}
}

func TestExtraDecodeConnackRefused(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	_, err := c.Decode([]byte{0x20, 0x02, 0x00, 0x05})
	if err == nil {
		t.Fatal("expected error for refused connack")
	}
	var pe *kernel.ProtocolError
	if !errors.As(err, &pe) {
		t.Fatalf("err type = %T, want *kernel.ProtocolError", err)
	}
	if pe.Code != "5" {
		t.Errorf("code = %q, want 5", pe.Code)
	}
	// Truncated connack payload.
	if _, err := c.Decode([]byte{0x20, 0x02, 0x00}); err == nil {
		t.Error("expected error for truncated connack")
	}
}

func TestExtraDecodeSubackFailure(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	_, err := c.Decode([]byte{0x90, 0x03, 0x00, 0x01, 0x80})
	if err == nil {
		t.Fatal("expected error for suback with 0x80")
	}
	var pe *kernel.ProtocolError
	if !errors.As(err, &pe) {
		t.Fatalf("err type = %T, want *kernel.ProtocolError", err)
	}
	// Mixed return codes containing 0x80 must also error.
	if _, err := c.Decode([]byte{0x90, 0x04, 0x00, 0x01, 0x00, 0x80}); err == nil {
		t.Fatal("expected error for suback containing 0x80")
	}
	// Too short for packet id + return code.
	if _, err := c.Decode([]byte{0x90, 0x02, 0x00, 0x01}); err == nil {
		t.Error("expected error for short suback payload")
	}
}

func TestExtraEncodeConnectAuth(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	raw, err := c.Encode(&kernel.Request{
		Function: "connect",
		Metadata: map[string]any{
			"client_id":  "c",
			"keep_alive": float64(30),
			"username":   "u",
			"password":   "p",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{
		0x10, 0x13,
		0x00, 0x04, 'M', 'Q', 'T', 'T', 0x04, 0xC2, 0x00, 0x1E,
		0x00, 0x01, 'c',
		0x00, 0x01, 'u',
		0x00, 0x01, 'p',
	}
	if !bytes.Equal(raw, want) {
		t.Errorf("connect = % X, want % X", raw, want)
	}
	// Username only sets 0x82 and omits the password field.
	raw, err = c.Encode(&kernel.Request{
		Function: "connect",
		Metadata: map[string]any{"client_id": "c", "keep_alive": float64(30), "username": "u"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if raw[9] != 0x82 {
		t.Errorf("connect flags = 0x%02X, want 0x82", raw[9])
	}
	// Password without username is invalid in MQTT 3.1.1.
	if _, err := c.Encode(&kernel.Request{
		Function: "connect",
		Metadata: map[string]any{"password": "p"},
	}); err == nil {
		t.Error("expected error for password without username")
	}
	// keep_alive accepts integer metadata and rejects out-of-range values.
	if _, err := c.Encode(&kernel.Request{
		Function: "connect",
		Metadata: map[string]any{"keep_alive": uint16(10)},
	}); err != nil {
		t.Errorf("integer keep_alive rejected: %v", err)
	}
	if _, err := c.Encode(&kernel.Request{
		Function: "connect",
		Metadata: map[string]any{"keep_alive": float64(70000)},
	}); err == nil {
		t.Error("expected error for keep_alive > 65535")
	}
}

func TestExtraVariantsTLS(t *testing.T) {
	p := New()
	variants := p.Variants()
	for _, want := range []string{"tcp", "ws", "tls", "wss"} {
		found := false
		for _, v := range variants {
			if v == want {
				found = true
			}
		}
		if !found {
			t.Errorf("Variants() missing %q: %v", want, variants)
		}
		if _, err := p.NewCodec(want); err != nil {
			t.Errorf("NewCodec(%q) error: %v", want, err)
		}
	}
	if _, err := p.NewCodec("udp"); err == nil {
		t.Error("expected error for unsupported variant")
	}
}

func TestExtraEncodeConnectExact(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	raw, err := c.Encode(&kernel.Request{
		Function: "connect",
		Metadata: map[string]any{"client_id": "test1", "keep_alive": float64(30)},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0x10, 0x11, 0x00, 0x04, 'M', 'Q', 'T', 'T', 0x04, 0x02, 0x00, 0x1E, 0x00, 0x05, 't', 'e', 's', 't', '1'}
	if !bytes.Equal(raw, want) {
		t.Errorf("connect = % X, want % X", raw, want)
	}
}

func TestExtraEncodePublishExact(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	raw, err := c.Encode(&kernel.Request{Function: "publish", Address: "a/b", Data: []byte{0x01, 0x02}})
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0x30, 0x07, 0x00, 0x03, 'a', '/', 'b', 0x01, 0x02}
	if !bytes.Equal(raw, want) {
		t.Errorf("publish = % X, want % X", raw, want)
	}
}

func TestExtraUnknownFunction(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	if _, err := c.Encode(&kernel.Request{Function: "bogus"}); err == nil {
		t.Fatal("expected error for unknown function")
	}
}

func TestExtraDecodeTooShort(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	if _, err := c.Decode([]byte{0x30}); err == nil {
		t.Fatal("expected error for 1-byte frame")
	}
}

func TestExtraDecodeMalformedRemainingLength(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	// Continuation bit set but no terminating byte.
	if _, err := c.Decode([]byte{0x30, 0x80}); err == nil {
		t.Fatal("expected error for truncated remaining length")
	}
	// Five continuation bytes exceed the 4-byte MQTT limit.
	if _, err := c.Decode([]byte{0x30, 0x80, 0x80, 0x80, 0x80, 0x01}); err == nil {
		t.Fatal("expected error for remaining length > 4 bytes")
	}
}

func TestExtraEncodeTopicTooLong(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	if _, err := c.Encode(&kernel.Request{
		Function: "publish",
		Address:  strings.Repeat("a", 65536),
	}); err == nil {
		t.Fatal("expected error for topic longer than 65535 bytes")
	}
}
