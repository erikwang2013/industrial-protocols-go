// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package devicenet

import (
	"fmt"
	"strings"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
	"github.com/erikwang2013/industrial-protocols-go/kernel/bridge"
)

// DeviceNetProtocol implements kernel.Protocol for DeviceNet over CAN bus.
type DeviceNetProtocol struct{}

// New creates a new DeviceNetProtocol.
func New() *DeviceNetProtocol { return &DeviceNetProtocol{} }

// Name returns the protocol identifier.
func (p *DeviceNetProtocol) Name() string { return "devicenet" }

// Variants returns supported transport variants.
func (p *DeviceNetProtocol) Variants() []string { return []string{"can", "gateway"} }

// DefaultPort returns the default TCP port for gateway connections.
func (p *DeviceNetProtocol) DefaultPort() int { return 2001 }

// NewCodec creates a codec for the given variant.
func (p *DeviceNetProtocol) NewCodec(v string) (kernel.Codec, error) {
	switch v {
	case "can":
		return &dnCodec{macID: 0}, nil
	case "gateway":
		return &dnGatewayCodec{}, nil
	default:
		return nil, fmt.Errorf("devicenet: unsupported variant %q", v)
	}
}

// dnCodec implements kernel.Codec for DeviceNet via CAN bus.
// Uses Group 2 messages (0x400 + NodeID) for predefined master/slave connections.
type dnCodec struct {
	macID byte
}

// Encode serializes a kernel.Request into a CAN frame or wire data.
func (c *dnCodec) Encode(req *kernel.Request) ([]byte, error) {
	switch req.Function {
	case "open":
		// Explicit connection open: Group 3, Message ID 6
		return bridge.MarshalCANFrame(bridge.CANFrame{
			ID:   uint32(c.macID) << 16,
			Data: []byte{0x4B, 0x03, 0x01, 0x01, 0x01, 0x00},
			Ext:  true,
		})

	case "poll":
		// Group 2 poll request (master to slave)
		data := req.Data
		if len(data) > 8 {
			return nil, fmt.Errorf("devicenet: poll payload length %d exceeds 8 bytes", len(data))
		}
		// Pad to 8 bytes if shorter
		padded := make([]byte, 8)
		copy(padded, data)
		id := uint32(0x400 | uint32(c.macID))
		return bridge.MarshalCANFrame(bridge.CANFrame{ID: id, Data: padded})

	default:
		return nil, fmt.Errorf("devicenet: unknown function %q", req.Function)
	}
}

// Decode deserializes wire data into a kernel.Response.
func (c *dnCodec) Decode(data []byte) (*kernel.Response, error) {
	f, err := bridge.UnmarshalCANFrame(data)
	if err != nil {
		return nil, fmt.Errorf("devicenet: %w", err)
	}
	return &kernel.Response{
		Data:     f.Data,
		Metadata: map[string]any{"can_id": f.ID, "ext": f.Ext},
	}, nil
}

// dnGatewayCodec implements kernel.Codec for DeviceNet via TCP gateway.
// Commands are sent as plain-text: "function hexdata\n".
type dnGatewayCodec struct{}

// Encode serializes a request as a plain-text gateway command.
func (c *dnGatewayCodec) Encode(req *kernel.Request) ([]byte, error) {
	if err := kernel.ValidateToken(req.Function); err != nil {
		return nil, err
	}
	if err := kernel.ValidateToken(req.Address); err != nil {
		return nil, err
	}
	cmd := fmt.Sprintf("%s %x\n", req.Function, req.Data)
	return []byte(cmd), nil
}

// Decode deserializes the gateway response.
func (c *dnGatewayCodec) Decode(data []byte) (*kernel.Response, error) {
	line := strings.TrimSpace(string(data))
	if strings.HasPrefix(line, "ERROR") || strings.HasPrefix(line, "error") {
		return nil, fmt.Errorf("devicenet: gateway error: %s", line)
	}
	return &kernel.Response{Data: data}, nil
}
