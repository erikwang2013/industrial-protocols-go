// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package vme

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

const vmeAddressSpaceSize = uint64(1) << 32

// VMEProtocol implements kernel.Protocol for VME/VPX bus access via procfs.
type VMEProtocol struct{}

// New creates a new VMEProtocol.
func New() *VMEProtocol { return &VMEProtocol{} }

// Name returns the protocol identifier.
func (p *VMEProtocol) Name() string { return "vme" }

// Variants returns supported transport variants.
func (p *VMEProtocol) Variants() []string { return []string{"vme"} }

// DefaultPort returns the default port (0 for memory-mapped bus).
func (p *VMEProtocol) DefaultPort() int { return 0 }

// NewCodec creates a codec for VME bus access.
func (p *VMEProtocol) NewCodec(variant string) (kernel.Codec, error) {
	if variant != "vme" {
		return nil, fmt.Errorf("vme: unsupported variant %q", variant)
	}
	return &vmeCodec{}, nil
}

// vmeCodec frames requests as address(4, big-endian) | data so the A32 bus
// address from Request.Address is carried with the payload.
type vmeCodec struct{}

// Encode prepends the bus address parsed from Request.Address.
func (c *vmeCodec) Encode(req *kernel.Request) ([]byte, error) {
	addr, err := parseAddress(req.Address)
	if err != nil {
		return nil, err
	}
	if addr+uint64(len(req.Data)) > vmeAddressSpaceSize {
		return nil, fmt.Errorf("vme: range [0x%X, %X) exceeds 32-bit address space", addr, addr+uint64(len(req.Data)))
	}
	out := make([]byte, 4+len(req.Data))
	binary.BigEndian.PutUint32(out[:4], uint32(addr))
	copy(out[4:], req.Data)
	return out, nil
}

// Decode splits the address header from the payload.
func (c *vmeCodec) Decode(data []byte) (*kernel.Response, error) {
	if len(data) < 4 {
		return nil, fmt.Errorf("vme: frame too short (%d bytes)", len(data))
	}
	addr := binary.BigEndian.Uint32(data[:4])
	if uint64(addr)+uint64(len(data)-4) > vmeAddressSpaceSize {
		return nil, fmt.Errorf("vme: frame range exceeds 32-bit address space")
	}
	return &kernel.Response{
		Address: fmt.Sprintf("0x%X", addr),
		Data:    data[4:],
	}, nil
}

func parseAddress(s string) (uint64, error) {
	if s == "" {
		return 0, nil
	}
	v, base := s, 10
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		v, base = s[2:], 16
	}
	addr, err := strconv.ParseUint(v, base, 32)
	if err != nil {
		return 0, fmt.Errorf("vme: invalid address %q: %w", s, err)
	}
	return addr, nil
}
