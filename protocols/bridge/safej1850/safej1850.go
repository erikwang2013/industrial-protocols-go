// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package safej1850

import (
	"fmt"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
	"github.com/erikwang2013/industrial-protocols-go/kernel/bridge"
)

// SafeJ1850Protocol implements kernel.Protocol for SAE J1850 OBD-II.
type SafeJ1850Protocol struct{}

// New creates a new SafeJ1850Protocol.
func New() *SafeJ1850Protocol { return &SafeJ1850Protocol{} }

// Name returns the protocol identifier.
func (p *SafeJ1850Protocol) Name() string { return "safej1850" }

// Variants returns supported transport variants.
func (p *SafeJ1850Protocol) Variants() []string { return []string{"serial"} }

// DefaultPort returns the default port (0 for serial).
func (p *SafeJ1850Protocol) DefaultPort() int { return 0 }

// NewCodec creates a codec for the given variant. Only "serial" is supported.
func (p *SafeJ1850Protocol) NewCodec(variant string) (kernel.Codec, error) {
	if variant != "serial" {
		return nil, fmt.Errorf("safej1850: unsupported variant %q", variant)
	}
	return &j1850Codec{
		targetAddr: 0x01, // Default: ECM (Engine Control Module)
		sourceAddr: 0xF1, // Default: scan tool
	}, nil
}

// j1850Codec serializes J1850 OBD-II messages using the same 16-byte
// can_frame layout as the automotive/saej1850 codec so serial bridges can
// tunnel frames unchanged.
//
// 29-bit ID layout:
//
//	Bits 28-26: Priority (0-7, default 6)
//	Bit  25:    Reserved (0)
//	Bits 23-16: PF (Parameter Format / Header)
//	Bits 15-8:  PS (Parameter Specific / target or source)
//	Bits 7-0:   SA (Source Address)
type j1850Codec struct {
	targetAddr byte
	sourceAddr byte
	priority   byte
}

// Encode serializes a kernel.Request into a 16-byte can_frame.
func (c *j1850Codec) Encode(req *kernel.Request) ([]byte, error) {
	switch req.Function {
	case "diag_request":
		data := c.buildDiagPayload(req)
		return bridge.MarshalCANFrame(bridge.CANFrame{ID: c.buildPhysicalReqID(), Data: data, Ext: true})

	case "diag_response":
		data := req.Data
		if len(data) > 8 {
			return nil, fmt.Errorf("safej1850: payload length %d exceeds 8 bytes", len(data))
		}
		return bridge.MarshalCANFrame(bridge.CANFrame{ID: c.buildPhysicalRespID(), Data: data, Ext: true})

	case "mode01":
		pid := byte(0x00)
		if u, ok := kernel.ToUint(req.Metadata["pid"]); ok {
			pid = byte(u)
		}
		return bridge.MarshalCANFrame(bridge.CANFrame{
			ID:   c.buildPhysicalReqID(),
			Data: []byte{0x02, 0x01, pid, 0x00, 0x00, 0x00, 0x00, 0x00},
			Ext:  true,
		})

	case "mode03":
		return bridge.MarshalCANFrame(bridge.CANFrame{
			ID:   c.buildPhysicalReqID(),
			Data: []byte{0x02, 0x03, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
			Ext:  true,
		})

	case "mode0A":
		return bridge.MarshalCANFrame(bridge.CANFrame{
			ID:   c.buildPhysicalReqID(),
			Data: []byte{0x02, 0x0A, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00},
			Ext:  true,
		})

	case "broadcast":
		data := req.Data
		if len(data) > 8 {
			return nil, fmt.Errorf("safej1850: payload length %d exceeds 8 bytes", len(data))
		}
		return bridge.MarshalCANFrame(bridge.CANFrame{ID: c.buildFunctionalID(), Data: data, Ext: true})

	default:
		return nil, fmt.Errorf("safej1850: unknown function %q", req.Function)
	}
}

// Decode deserializes a 16-byte can_frame into a kernel.Response.
func (c *j1850Codec) Decode(data []byte) (*kernel.Response, error) {
	f, err := bridge.UnmarshalCANFrame(data)
	if err != nil {
		return nil, fmt.Errorf("safej1850: %w", err)
	}
	id := f.ID
	priority := byte((id >> 26) & 0x07)
	pf := byte((id >> 16) & 0xFF)
	ps := byte((id >> 8) & 0xFF)
	sa := byte(id & 0xFF)

	meta := map[string]any{
		"can_id":   f.ID,
		"ext":      f.Ext,
		"priority": priority,
		"pf":       pf,
		"ps":       ps,
		"sa":       sa,
	}
	if pf == 0xDA && sa == 0xF1 {
		meta["type"] = "physical_request"
	} else if pf == 0xDA && ps == 0xF1 {
		meta["type"] = "physical_response"
	} else if pf == 0xDB {
		meta["type"] = "functional_request"
	}
	return &kernel.Response{Data: f.Data, Metadata: meta}, nil
}

func (c *j1850Codec) priorityOr6() uint32 {
	if c.priority == 0 {
		return 6
	}
	return uint32(c.priority)
}

func (c *j1850Codec) buildPhysicalReqID() uint32 {
	return (c.priorityOr6() << 26) | (0xDA << 16) | (uint32(c.targetAddr) << 8) | uint32(c.sourceAddr)
}

func (c *j1850Codec) buildPhysicalRespID() uint32 {
	return (c.priorityOr6() << 26) | (0xDA << 16) | (uint32(c.sourceAddr) << 8) | uint32(c.targetAddr)
}

func (c *j1850Codec) buildFunctionalID() uint32 {
	return (c.priorityOr6() << 26) | (0xDB << 16) | (0x33 << 8) | uint32(c.sourceAddr)
}

func (c *j1850Codec) buildDiagPayload(req *kernel.Request) []byte {
	mode := byte(0x01)
	if u, ok := kernel.ToUint(req.Metadata["mode"]); ok {
		mode = byte(u)
	}
	pid := byte(0x00)
	if u, ok := kernel.ToUint(req.Metadata["pid"]); ok {
		pid = byte(u)
	}
	return []byte{0x02, mode, pid, 0x00, 0x00, 0x00, 0x00, 0x00}
}
