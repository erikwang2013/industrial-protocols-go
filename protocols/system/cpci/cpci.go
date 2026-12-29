// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package cpci

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

const cpciConfigSpaceSize = 4096

// CPCIProtocol implements kernel.Protocol for CompactPCI bus access via sysfs.
type CPCIProtocol struct{}

// New creates a new CPCIProtocol.
func New() *CPCIProtocol { return &CPCIProtocol{} }

// Name returns the protocol identifier.
func (p *CPCIProtocol) Name() string { return "cpci" }

// Variants returns supported transport variants.
func (p *CPCIProtocol) Variants() []string { return []string{"cpci"} }

// DefaultPort returns the default port (0 for memory-mapped bus).
func (p *CPCIProtocol) DefaultPort() int { return 0 }

// NewCodec creates a codec for CompactPCI config space access.
func (p *CPCIProtocol) NewCodec(variant string) (kernel.Codec, error) {
	if variant != "cpci" {
		return nil, fmt.Errorf("cpci: unsupported variant %q", variant)
	}
	return &cpciCodec{}, nil
}

// cpciCodec frames requests as offset(4, big-endian) | data so the config
// space offset from Request.Address is carried with the payload.
type cpciCodec struct{}

// Encode prepends the config space offset parsed from Request.Address.
func (c *cpciCodec) Encode(req *kernel.Request) ([]byte, error) {
	off, err := parseOffset(req.Address)
	if err != nil {
		return nil, err
	}
	if off >= cpciConfigSpaceSize || off+uint64(len(req.Data)) > cpciConfigSpaceSize {
		return nil, fmt.Errorf("cpci: range [0x%X, %X) exceeds config space size %d", off, off+uint64(len(req.Data)), cpciConfigSpaceSize)
	}
	out := make([]byte, 4+len(req.Data))
	binary.BigEndian.PutUint32(out[:4], uint32(off))
	copy(out[4:], req.Data)
	return out, nil
}

// Decode splits the offset header from the payload.
func (c *cpciCodec) Decode(data []byte) (*kernel.Response, error) {
	if len(data) < 4 {
		return nil, fmt.Errorf("cpci: frame too short (%d bytes)", len(data))
	}
	off := binary.BigEndian.Uint32(data[:4])
	if off >= cpciConfigSpaceSize || uint64(off)+uint64(len(data)-4) > cpciConfigSpaceSize {
		return nil, fmt.Errorf("cpci: frame range exceeds config space size %d", cpciConfigSpaceSize)
	}
	return &kernel.Response{
		Address: fmt.Sprintf("0x%X", off),
		Data:    data[4:],
	}, nil
}

func parseOffset(addr string) (uint64, error) {
	if addr == "" {
		return 0, nil
	}
	s, base := addr, 10
	if strings.HasPrefix(addr, "0x") || strings.HasPrefix(addr, "0X") {
		s, base = addr[2:], 16
	}
	v, err := strconv.ParseUint(s, base, 32)
	if err != nil {
		return 0, fmt.Errorf("cpci: invalid offset %q: %w", addr, err)
	}
	return v, nil
}
