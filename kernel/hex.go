// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package kernel

import (
	"encoding/hex"
	"fmt"
	"strings"
)

// ParseHex decodes a hex string with optional "0x" prefixes and spaces
// (e.g. "0x48 0x65" or "4865") into bytes. Odd-length or invalid strings error.
func ParseHex(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "0x")
	s = strings.TrimPrefix(s, "0X")
	s = strings.ReplaceAll(s, "0x", "")
	s = strings.ReplaceAll(s, "0X", "")
	s = strings.ReplaceAll(s, " ", "")
	if s == "" {
		return nil, fmt.Errorf("parse hex: empty input")
	}
	if len(s)%2 != 0 {
		return nil, fmt.Errorf("parse hex: odd length %d in %q", len(s), s)
	}
	b, err := hex.DecodeString(s)
	if err != nil {
		return nil, fmt.Errorf("parse hex %q: %w", s, err)
	}
	return b, nil
}
