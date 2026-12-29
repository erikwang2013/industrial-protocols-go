// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package dnp3

import (
	"encoding/binary"
	"testing"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

func TestExtraCRC16DNPKnownVector(t *testing.T) {
	// Published CRC-16/DNP check value for "123456789" is 0xEA82.
	if got := crc16DNP([]byte("123456789")); got != 0xEA82 {
		t.Errorf("crc16DNP(123456789) = 0x%04X, want 0xEA82", got)
	}
}

func TestExtraDecodeTPDUShortLength(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("decodeTPDU panicked on length < 5: %v", r)
		}
	}()
	c, _ := New().NewCodec("tcp")
	frame := []byte{TPDUStart1, TPDUStart2, 0x02, 0, 0, 0, 0, 0}
	crc := crc16DNP(frame[2:8])
	frame = append(frame, byte(crc), byte(crc>>8), 0x00, 0x00)
	if _, err := c.Decode(frame); err == nil {
		t.Fatal("expected parse error for length < 5")
	}
}

func TestExtraDecodeTPDUTruncatedLength(t *testing.T) {
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("decodeTPDU panicked on truncated length: %v", r)
		}
	}()
	c, _ := New().NewCodec("tcp")
	frame := []byte{TPDUStart1, TPDUStart2, 0x0F, 0x44, 0, 0, 0, 0} // length 15
	crc := crc16DNP(frame[2:8])
	frame = append(frame, byte(crc), byte(crc>>8), 0xAB, 0xCD)
	if _, err := c.Decode(frame); err == nil {
		t.Fatal("expected parse error for truncated length")
	}
}

func TestExtraRealCRCHeaderVector(t *testing.T) {
	// Independently computed CRC-16/DNP over length+control+dest+src
	// ([07 C1 02 00 01 00]) is 0x30EE; over the old wrong range [C1 02 00 01 00]
	// it is 0xEED0.
	hdr := []byte{0x07, 0xC1, 0x02, 0x00, 0x01, 0x00}
	if got := crc16DNP(hdr); got != 0x30EE {
		t.Errorf("crc16DNP(header) = 0x%04X, want 0x30EE", got)
	}
	if got := crc16DNP(hdr[1:]); got != 0xEED0 {
		t.Errorf("crc16DNP(header[1:]) = 0xEED0 sanity check got 0x%04X", got)
	}
	// Encoded read frame: header CRC little-endian EE 30, APDU [C1 01] CRC EB D2.
	c, _ := New().NewCodec("tcp")
	raw, err := c.Encode(&kernel.Request{Function: "read"})
	if err != nil {
		t.Fatal(err)
	}
	want := []byte{0x05, 0x64, 0x07, 0xC1, 0x02, 0x00, 0x01, 0x00, 0xEE, 0x30, 0xC1, 0x01, 0xEB, 0xD2}
	if len(raw) != len(want) {
		t.Fatalf("len = %d, want %d (% X)", len(raw), len(want), raw)
	}
	for i := range want {
		if raw[i] != want[i] {
			t.Errorf("raw = % X, want % X", raw, want)
			break
		}
	}
}

func TestExtraMissingOrBadAPDUCRC(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	raw, err := c.Encode(&kernel.Request{Function: "read"})
	if err != nil {
		t.Fatal(err)
	}
	// Missing trailing APDU CRC must error instead of being skipped.
	if _, err := c.Decode(raw[:len(raw)-2]); err == nil {
		t.Error("expected error for missing APDU CRC")
	}
	// Corrupted APDU CRC must error.
	bad := append([]byte(nil), raw...)
	bad[len(bad)-1] ^= 0xFF
	if _, err := c.Decode(bad); err == nil {
		t.Error("expected error for bad APDU CRC")
	}
	// Corrupted header CRC must error.
	bad = append([]byte(nil), raw...)
	bad[8] ^= 0xFF
	if _, err := c.Decode(bad); err == nil {
		t.Error("expected error for bad header CRC")
	}
}

func TestExtraSeqConcurrent(t *testing.T) {
	codec, _ := New().NewCodec("tcp")
	const n = 16
	seqs := make(chan byte, n)
	for i := 0; i < n; i++ {
		go func() {
			raw, err := codec.Encode(&kernel.Request{Function: "read"})
			if err != nil || len(raw) < 4 {
				t.Errorf("encode: %v", err)
				seqs <- 0xFF
				return
			}
			seqs <- raw[3] & 0x3F
		}()
	}
	seen := make(map[byte]bool, n)
	for i := 0; i < n; i++ {
		s := <-seqs
		if s == 0xFF || seen[s] {
			t.Errorf("duplicate or invalid sequence %d", s)
		}
		seen[s] = true
	}
}

func TestExtraEncodeDecodeRoundTrip(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	raw, err := c.Encode(&kernel.Request{Function: "read"})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := c.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Metadata["function"] != int(FuncRead) {
		t.Errorf("function = %v, want 1", resp.Metadata["function"])
	}
	if resp.Metadata["fir"] != true || resp.Metadata["fin"] != true {
		t.Errorf("fir/fin = %v/%v, want true/true", resp.Metadata["fir"], resp.Metadata["fin"])
	}
	if resp.Metadata["sequence"] != 1 {
		t.Errorf("sequence = %v, want 1", resp.Metadata["sequence"])
	}
}

func TestExtraSeqIncrements(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	raw1, _ := c.Encode(&kernel.Request{Function: "class0_poll"})
	raw2, _ := c.Encode(&kernel.Request{Function: "class0_poll"})
	if raw1[3]&0x3F != 1 || raw2[3]&0x3F != 2 {
		t.Errorf("sequence went %d -> %d, want 1 -> 2", raw1[3]&0x3F, raw2[3]&0x3F)
	}
}

func TestExtraConfirmFunction(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	raw, _ := c.Encode(&kernel.Request{Function: "confirm"})
	resp, err := c.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Metadata["function"] != int(FuncConfirm) {
		t.Errorf("function = %v, want 0", resp.Metadata["function"])
	}
}

func TestExtraUnknownFunctionDefaultsClass0Poll(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	raw, _ := c.Encode(&kernel.Request{Function: "bogus"})
	resp, err := c.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Metadata["function"] != int(FuncRead) {
		t.Errorf("function = %v, want 1 (class 0 poll fallback)", resp.Metadata["function"])
	}
}

func TestExtraFrameTooShort(t *testing.T) {
	c, _ := New().NewCodec("tcp")
	if _, err := c.Decode(make([]byte, 9)); err == nil {
		t.Fatal("expected error for 9-byte frame")
	}
}

func TestExtraHeaderCRCByteOrder(t *testing.T) {
	// Header CRC is appended little-endian per DNP3.
	c, _ := New().NewCodec("tcp")
	raw, _ := c.Encode(&kernel.Request{Function: "read"})
	want := crc16DNP(raw[2:8])
	if got := binary.LittleEndian.Uint16(raw[8:10]); got != want {
		t.Errorf("header CRC = 0x%04X, want 0x%04X", got, want)
	}
}
