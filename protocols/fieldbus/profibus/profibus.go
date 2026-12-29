// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package profibus

import (
	"fmt"
	"strings"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

// ProfibusProtocol implements the kernel.Protocol interface for PROFIBUS
// gateways (Anybus Communicator / Siemens CP 5611 proxy).
type ProfibusProtocol struct{}

func New() *ProfibusProtocol { return &ProfibusProtocol{} }

func (p *ProfibusProtocol) Name() string       { return "profibus" }
func (p *ProfibusProtocol) Variants() []string { return []string{"gateway"} }
func (p *ProfibusProtocol) DefaultPort() int   { return 2000 }

func (p *ProfibusProtocol) NewCodec(v string) (kernel.Codec, error) {
	if v != "gateway" {
		return nil, fmt.Errorf("profibus: unsupported variant %q", v)
	}
	return &profibusCodec{}, nil
}

// profibusCodec encodes/decodes PROFIBUS ASCII frames over a GatewayBridge.
type profibusCodec struct{}

// Encode builds a PROFIBUS text request: <function> <address> [<hex data>]\r\n
func (c *profibusCodec) Encode(req *kernel.Request) ([]byte, error) {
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
func (c *profibusCodec) Decode(data []byte) (*kernel.Response, error) {
	line := strings.TrimSpace(string(data))
	if strings.HasPrefix(line, "ERROR") || strings.HasPrefix(line, "error") {
		return nil, fmt.Errorf("profibus: gateway error: %s", line)
	}
	return &kernel.Response{Data: data}, nil
}
