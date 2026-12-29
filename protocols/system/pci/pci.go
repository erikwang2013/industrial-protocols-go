// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package pci

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

const pciConfigSpaceSize = 4096

// PCIProtocol implements kernel.Protocol for PCI/PCIe bus access via sysfs.
type PCIProtocol struct{}

// New creates a new PCIProtocol.
func New() *PCIProtocol { return &PCIProtocol{} }

// Name returns the protocol identifier.
func (p *PCIProtocol) Name() string { return "pci" }

// Variants returns supported transport variants.
func (p *PCIProtocol) Variants() []string { return []string{"pci"} }

// DefaultPort returns the default port (0 for memory-mapped bus).
func (p *PCIProtocol) DefaultPort() int { return 0 }

// NewCodec creates a codec for PCI config space access.
func (p *PCIProtocol) NewCodec(variant string) (kernel.Codec, error) {
	if variant != "pci" {
		return nil, fmt.Errorf("pci: unsupported variant %q", variant)
	}
	return &pciCodec{}, nil
}

// pciCodec frames requests as offset(4, big-endian) | data so the config
// space offset from Request.Address is carried with the payload.
type pciCodec struct{}

// Encode prepends the config space offset parsed from Request.Address.
func (c *pciCodec) Encode(req *kernel.Request) ([]byte, error) {
	off, err := parseOffset(req.Address)
	if err != nil {
		return nil, err
	}
	if off >= pciConfigSpaceSize || off+uint64(len(req.Data)) > pciConfigSpaceSize {
		return nil, fmt.Errorf("pci: range [0x%X, %X) exceeds config space size %d", off, off+uint64(len(req.Data)), pciConfigSpaceSize)
	}
	out := make([]byte, 4+len(req.Data))
	binary.BigEndian.PutUint32(out[:4], uint32(off))
	copy(out[4:], req.Data)
	return out, nil
}

// Decode splits the offset header from the payload.
func (c *pciCodec) Decode(data []byte) (*kernel.Response, error) {
	if len(data) < 4 {
		return nil, fmt.Errorf("pci: frame too short (%d bytes)", len(data))
	}
	off := binary.BigEndian.Uint32(data[:4])
	if off >= pciConfigSpaceSize || uint64(off)+uint64(len(data)-4) > pciConfigSpaceSize {
		return nil, fmt.Errorf("pci: frame range exceeds config space size %d", pciConfigSpaceSize)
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
		return 0, fmt.Errorf("pci: invalid offset %q: %w", addr, err)
	}
	return v, nil
}
