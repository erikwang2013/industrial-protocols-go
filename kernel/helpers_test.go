// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package kernel

import (
	"errors"
	"testing"
)

func TestToUint(t *testing.T) {
	cases := []struct {
		in   any
		want uint64
		ok   bool
	}{
		{byte(7), 7, true},
		{int(8), 8, true},
		{uint32(9), 9, true},
		{float64(10), 10, true},
		{float64(10.5), 0, false},
		{float64(-1), 0, false},
		{int(-2), 0, false},
		{"7", 0, false},
		{nil, 0, false},
	}
	for _, tc := range cases {
		got, ok := ToUint(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("ToUint(%v) = (%d,%v), want (%d,%v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestValidateToken(t *testing.T) {
	for _, ok := range []string{"", "0x10", "AT+READ=1,2", "plc-1:502"} {
		if err := ValidateToken(ok); err != nil {
			t.Errorf("ValidateToken(%q) unexpected error: %v", ok, err)
		}
	}
	for _, bad := range []string{"1\nAT+WRITE", "a\rb", "a b", "x\x00y"} {
		err := ValidateToken(bad)
		if err == nil || !errors.Is(err, ErrInvalidToken) {
			t.Errorf("ValidateToken(%q) = %v, want ErrInvalidToken", bad, err)
		}
	}
}

func TestParseHex(t *testing.T) {
	got, err := ParseHex("0x48 0x65 6C6C6F")
	if err != nil || string(got) != "Hello" {
		t.Fatalf("ParseHex = %q, %v", got, err)
	}
	if _, err := ParseHex("F3A"); err == nil {
		t.Error("odd-length hex must fail")
	}
	if _, err := ParseHex(""); err == nil {
		t.Error("empty hex must fail")
	}
	if _, err := ParseHex("zz"); err == nil {
		t.Error("invalid hex must fail")
	}
}

func TestCRC16Modbus(t *testing.T) {
	// Standard CRC-16/MODBUS check value for "123456789" is 0x4B37.
	if got := CRC16Modbus([]byte("123456789")); got != 0x4B37 {
		t.Errorf("CRC16Modbus = 0x%04X, want 0x4B37", got)
	}
}
