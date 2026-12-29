// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package worldfip

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

const (
	worldFIPMagic   = 0x57F1
	worldFIPProduce = 0x01
	worldFIPConsume = 0x02
)

// WorldFIPProtocol implements the kernel.Protocol interface for WorldFIP
// gateways (FIP gateway / FIPIO agent).
type WorldFIPProtocol struct{}

func New() *WorldFIPProtocol { return &WorldFIPProtocol{} }

func (p *WorldFIPProtocol) Name() string       { return "worldfip" }
func (p *WorldFIPProtocol) Variants() []string { return []string{"gateway"} }
func (p *WorldFIPProtocol) DefaultPort() int   { return 2007 }

func (p *WorldFIPProtocol) NewCodec(v string) (kernel.Codec, error) {
	if v != "gateway" {
		return nil, fmt.Errorf("worldfip: unsupported variant %q", v)
	}
	return &worldfipCodec{}, nil
}

// worldfipCodec encodes/decodes WorldFIP produce/consume binary frames.
type worldfipCodec struct{}

// Encode builds a WorldFIP produce/consume binary frame.
// Frame: magic(2) | op(1) | tag(2) | length(2) | payload(n) | crc(2)
func (c *worldfipCodec) Encode(req *kernel.Request) ([]byte, error) {
	op := byte(worldFIPConsume)
	if req.Function == "write" || req.Function == "produce" {
		op = worldFIPProduce
	}

	if len(req.Data) > 0xFFFF {
		return nil, fmt.Errorf("worldfip: payload too long (%d bytes)", len(req.Data))
	}

	tag := uint16(0)
	if req.Address != "" {
		var err error
		tag, err = parseTag(req.Address)
		if err != nil {
			return nil, err
		}
	}
	if raw, ok := req.Metadata["tag"]; ok {
		v, ok := kernel.ToUint(raw)
		if !ok || v > 0xFFFF {
			return nil, fmt.Errorf("worldfip: invalid tag metadata %v", raw)
		}
		tag = uint16(v)
	}

	hdr := make([]byte, 7)
	binary.BigEndian.PutUint16(hdr[0:2], worldFIPMagic)
	hdr[2] = op
	binary.BigEndian.PutUint16(hdr[3:5], tag)
	binary.BigEndian.PutUint16(hdr[5:7], uint16(len(req.Data)))

	frame := append(hdr, req.Data...)
	crc := kernel.CRC16Modbus(frame)
	crcEnd := make([]byte, 2)
	binary.BigEndian.PutUint16(crcEnd, crc)
	frame = append(frame, crcEnd...)

	return frame, nil
}

// Decode parses a WorldFIP binary response frame.
func (c *worldfipCodec) Decode(data []byte) (*kernel.Response, error) {
	if len(data) < 9 {
		return nil, fmt.Errorf("worldfip: frame too short (%d bytes)", len(data))
	}
	magic := binary.BigEndian.Uint16(data[0:2])
	if magic != worldFIPMagic {
		return nil, fmt.Errorf("worldfip: invalid magic %04X", magic)
	}

	op := data[2]
	tag := binary.BigEndian.Uint16(data[3:5])
	length := binary.BigEndian.Uint16(data[5:7])

	payloadEnd := 7 + int(length)
	if payloadEnd+2 > len(data) {
		return nil, fmt.Errorf("worldfip: data length mismatch")
	}
	payload := data[7:payloadEnd]

	expectedCRC := binary.BigEndian.Uint16(data[payloadEnd : payloadEnd+2])
	computedCRC := kernel.CRC16Modbus(data[:payloadEnd])
	if expectedCRC != computedCRC {
		return nil, fmt.Errorf("worldfip: CRC mismatch")
	}

	return &kernel.Response{
		Data: payload,
		Metadata: map[string]any{
			"tag":       int(tag),
			"operation": int(op),
		},
	}, nil
}

func parseTag(addr string) (uint16, error) {
	s, base := addr, 10
	if strings.HasPrefix(addr, "0x") || strings.HasPrefix(addr, "0X") {
		s, base = addr[2:], 16
	}
	v, err := strconv.ParseUint(s, base, 16)
	if err != nil {
		return 0, fmt.Errorf("worldfip: invalid address %q: %w", addr, err)
	}
	return uint16(v), nil
}
