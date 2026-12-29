// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package canopen

import (
	"fmt"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
	"github.com/erikwang2013/industrial-protocols-go/kernel/bridge"
)

// CanOpenProtocol implements kernel.Protocol for CANopen over CAN bus.
type CanOpenProtocol struct{}

// New creates a new CanOpenProtocol.
func New() *CanOpenProtocol { return &CanOpenProtocol{} }

// Name returns the protocol identifier.
func (p *CanOpenProtocol) Name() string { return "canopen" }

// Variants returns supported transport variants.
func (p *CanOpenProtocol) Variants() []string { return []string{"can"} }

// DefaultPort returns the default port (0 for CAN bus).
func (p *CanOpenProtocol) DefaultPort() int { return 0 }

// NewCodec creates a codec for the given variant. Only "can" is supported.
// The codec uses Node-ID 1 by default; use driver.NewSocketCANDriver or set manually.
func (p *CanOpenProtocol) NewCodec(v string) (kernel.Codec, error) {
	if v != "can" {
		return nil, fmt.Errorf("canopen: unsupported variant %q", v)
	}
	return &canopenCodec{nodeID: 1}, nil
}

// canopenCodec encodes/decodes CANopen frames to/from CAN bus wire format.
// CAN ID layout (standard 11-bit):
//
//	NMT     = 0x000
//	SYNC    = 0x080
//	SDO tx  = 0x580 + NodeID
//	SDO rx  = 0x600 + NodeID
//	PDO1 tx = 0x180 + NodeID
//	Heartbeat = 0x700 + NodeID
type canopenCodec struct {
	nodeID byte
}

// Encode serializes a kernel.Request into a CAN frame.
func (c *canopenCodec) Encode(req *kernel.Request) ([]byte, error) {
	switch req.Function {
	case "sdo_read":
		index, sub := c.getSDOAddr(req)
		return bridge.MarshalCANFrame(bridge.CANFrame{
			ID:   0x600 + uint32(c.nodeID),
			Data: []byte{0x40, byte(index), byte(index >> 8), sub, 0, 0, 0, 0},
		})

	case "sdo_write":
		index, sub := c.getSDOAddr(req)
		var cmd byte
		switch len(req.Data) {
		case 1:
			cmd = 0x2F
		case 2:
			cmd = 0x2B
		case 3:
			cmd = 0x27
		case 4:
			cmd = 0x23
		default:
			return nil, fmt.Errorf("canopen: unsupported SDO write length %d", len(req.Data))
		}
		f := bridge.CANFrame{
			ID:   0x600 + uint32(c.nodeID),
			Data: []byte{cmd, byte(index), byte(index >> 8), sub, 0, 0, 0, 0},
		}
		copy(f.Data[4:], req.Data)
		return bridge.MarshalCANFrame(f)

	case "nmt_start":
		return bridge.MarshalCANFrame(bridge.CANFrame{
			ID: 0x000, Data: []byte{0x01, c.nodeID},
		})

	case "nmt_stop":
		return bridge.MarshalCANFrame(bridge.CANFrame{
			ID: 0x000, Data: []byte{0x02, c.nodeID},
		})

	case "nmt_reset":
		return bridge.MarshalCANFrame(bridge.CANFrame{
			ID: 0x000, Data: []byte{0x82, c.nodeID},
		})

	case "heartbeat":
		return bridge.MarshalCANFrame(bridge.CANFrame{
			ID: 0x700 + uint32(c.nodeID), Data: []byte{0x05},
		})

	default:
		return nil, fmt.Errorf("canopen: unknown function %q", req.Function)
	}
}

// Decode deserializes a CAN frame into a kernel.Response.
func (c *canopenCodec) Decode(data []byte) (*kernel.Response, error) {
	f, err := bridge.UnmarshalCANFrame(data)
	if err != nil {
		return nil, fmt.Errorf("canopen: %w", err)
	}
	meta := map[string]any{
		"can_id": f.ID,
		"ext":    f.Ext,
	}
	if f.ID == 0x700+uint32(c.nodeID) {
		state := "unknown"
		if len(f.Data) > 0 {
			switch f.Data[0] {
			case 0x00:
				state = "bootup"
			case 0x04:
				state = "stopped"
			case 0x05:
				state = "operational"
			case 0x7F:
				state = "pre-operational"
			}
		}
		meta["type"] = state
	}
	if len(f.Data) > 0 && f.Data[0] == 0x80 {
		code := fmt.Sprintf("%X", f.Data)
		if len(f.Data) >= 8 {
			code = fmt.Sprintf("%X", f.Data[4:8])
		}
		return nil, &kernel.ProtocolError{
			Code:    code,
			Message: "SDO abort",
			Raw:     f.Data,
		}
	}
	return &kernel.Response{Data: f.Data, Metadata: meta}, nil
}

// getSDOAddr extracts the object dictionary index and sub-index from request metadata.
func (c *canopenCodec) getSDOAddr(req *kernel.Request) (uint16, byte) {
	var index uint16 = 0x1000
	var sub byte
	if v, ok := req.Metadata["index"]; ok {
		if u, ok := kernel.ToUint(v); ok {
			index = uint16(u)
		}
	}
	if v, ok := req.Metadata["sub"]; ok {
		if u, ok := kernel.ToUint(v); ok {
			sub = byte(u)
		}
	}
	return index, sub
}
