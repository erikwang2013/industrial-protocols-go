// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package asinterface

import (
	"fmt"
	"strings"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

// AsInterfaceProtocol implements the kernel.Protocol interface for AS-Interface
// gateways (Bihl+Wiedemann / Pepperl+Fuchs).
type AsInterfaceProtocol struct{}

func New() *AsInterfaceProtocol { return &AsInterfaceProtocol{} }

func (p *AsInterfaceProtocol) Name() string       { return "asinterface" }
func (p *AsInterfaceProtocol) Variants() []string { return []string{"gateway"} }
func (p *AsInterfaceProtocol) DefaultPort() int   { return 2003 }

func (p *AsInterfaceProtocol) NewCodec(v string) (kernel.Codec, error) {
	if v != "gateway" {
		return nil, fmt.Errorf("asinterface: unsupported variant %q", v)
	}
	return &asinterfaceCodec{}, nil
}

// asinterfaceCodec encodes/decodes AS-Interface ASCII slave address commands.
type asinterfaceCodec struct{}

// Encode builds an AS-Interface text command: <function> <slave> [<hex param>]\r\n
func (c *asinterfaceCodec) Encode(req *kernel.Request) ([]byte, error) {
	if err := kernel.ValidateToken(req.Function); err != nil {
		return nil, err
	}
	if err := kernel.ValidateToken(req.Address); err != nil {
		return nil, err
	}
	cmd := fmt.Sprintf("%s %s\r\n", req.Function, req.Address)
	if len(req.Data) > 0 {
		cmd = fmt.Sprintf("%s %s %X\r\n", req.Function, req.Address, req.Data)
	}
	return []byte(cmd), nil
}

// Decode returns the raw gateway response as a kernel.Response.
func (c *asinterfaceCodec) Decode(data []byte) (*kernel.Response, error) {
	line := strings.TrimSpace(string(data))
	if strings.HasPrefix(line, "ERROR") || strings.HasPrefix(line, "error") {
		return nil, fmt.Errorf("asinterface: gateway error: %s", line)
	}
	return &kernel.Response{Data: data}, nil
}
