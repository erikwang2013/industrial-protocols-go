// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package modbusplus

import (
	"encoding/binary"
	"fmt"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

const (
	mbpMagic    = 0x4D42
	mbpCmdRead  = 0x01
	mbpCmdWrite = 0x02
)

// ModbusPlusProtocol implements the kernel.Protocol interface for Modbus Plus
// gateways (Schneider SA85/BM85 bridge).
type ModbusPlusProtocol struct{}

func New() *ModbusPlusProtocol { return &ModbusPlusProtocol{} }

func (p *ModbusPlusProtocol) Name() string       { return "modbusplus" }
func (p *ModbusPlusProtocol) Variants() []string { return []string{"gateway", "cmd"} }
func (p *ModbusPlusProtocol) DefaultPort() int   { return 2010 }

func (p *ModbusPlusProtocol) NewCodec(v string) (kernel.Codec, error) {
	switch v {
	case "gateway", "cmd":
		return &modbusplusCodec{}, nil
	default:
		return nil, fmt.Errorf("modbusplus: unsupported variant %q", v)
	}
}

// modbusplusCodec encodes/decodes Modbus Plus token-passing binary frames.
type modbusplusCodec struct{}

// Encode builds a Modbus Plus binary frame.
// Frame: magic(2) | dest(1) | cmd(1) | length(2) | payload(n) | crc(2)
func (c *modbusplusCodec) Encode(req *kernel.Request) ([]byte, error) {
	cmd := byte(mbpCmdRead)
	if req.Function == "write" {
		cmd = mbpCmdWrite
	}

	if len(req.Data) > 0xFFFF {
		return nil, fmt.Errorf("modbusplus: payload too long (%d bytes)", len(req.Data))
	}

	dest := byte(1)
	if raw, ok := req.Metadata["dest"]; ok {
		v, ok := kernel.ToUint(raw)
		if !ok || v > 0xFF {
			return nil, fmt.Errorf("modbusplus: invalid dest metadata %v", raw)
		}
		dest = byte(v)
	}

	hdr := make([]byte, 6)
	binary.BigEndian.PutUint16(hdr[0:2], mbpMagic)
	hdr[2] = dest
	hdr[3] = cmd
	binary.BigEndian.PutUint16(hdr[4:6], uint16(len(req.Data)))

	frame := append(hdr, req.Data...)
	crc := kernel.CRC16Modbus(frame)
	crcEnd := make([]byte, 2)
	binary.LittleEndian.PutUint16(crcEnd, crc)
	frame = append(frame, crcEnd...)

	return frame, nil
}

// Decode parses a Modbus Plus binary response frame.
func (c *modbusplusCodec) Decode(data []byte) (*kernel.Response, error) {
	if len(data) < 8 {
		return nil, fmt.Errorf("modbusplus: frame too short (%d bytes)", len(data))
	}
	magic := binary.BigEndian.Uint16(data[0:2])
	if magic != mbpMagic {
		return nil, fmt.Errorf("modbusplus: invalid magic %04X", magic)
	}

	dest := data[2]
	cmd := data[3]
	length := binary.BigEndian.Uint16(data[4:6])

	payloadEnd := 6 + int(length)
	if payloadEnd+2 > len(data) {
		return nil, fmt.Errorf("modbusplus: data length mismatch")
	}
	payload := data[6:payloadEnd]

	expectedCRC := binary.LittleEndian.Uint16(data[payloadEnd : payloadEnd+2])
	computedCRC := kernel.CRC16Modbus(data[:payloadEnd])
	if expectedCRC != computedCRC {
		return nil, fmt.Errorf("modbusplus: CRC mismatch")
	}

	return &kernel.Response{
		Data: payload,
		Metadata: map[string]any{
			"dest":    int(dest),
			"command": int(cmd),
		},
	}, nil
}
