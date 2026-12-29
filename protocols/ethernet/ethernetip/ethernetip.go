// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package ethernetip

import (
	"encoding/binary"
	"fmt"
	"math"
	"sync/atomic"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

const (
	CmdRegisterSession   = 0x0065
	CmdUnRegisterSession = 0x0066
	CmdSendRRData        = 0x006F

	CIPServiceReadTag  = 0x4C
	CIPServiceWriteTag = 0x4D

	CIPItemNullAddress = 0x0000
	CIPItemUnconnected = 0x00B2
	CIPSegmentAnsiExt  = 0x91
)

type EthernetIPProtocol struct{}

func New() *EthernetIPProtocol { return &EthernetIPProtocol{} }

func (p *EthernetIPProtocol) Name() string       { return "ethernetip" }
func (p *EthernetIPProtocol) Variants() []string { return []string{"tcp"} }
func (p *EthernetIPProtocol) DefaultPort() int   { return 44818 }

func (p *EthernetIPProtocol) NewCodec(v string) (kernel.Codec, error) {
	if v != "tcp" {
		return nil, fmt.Errorf("ethernetip: unsupported variant %q", v)
	}
	return &enipCodec{}, nil
}

type enipCodec struct{ invokeID atomic.Uint32 }

func sessionFrom(req *kernel.Request) (uint32, error) {
	v, ok := req.Metadata["session"]
	if !ok {
		return 0, nil
	}
	n, ok := kernel.ToUint(v)
	if !ok || n > math.MaxUint32 {
		return 0, fmt.Errorf("ethernetip: invalid session %v", v)
	}
	return uint32(n), nil
}

func (c *enipCodec) Encode(req *kernel.Request) ([]byte, error) {
	switch req.Function {
	case "register_session":
		return c.encodeSession(CmdRegisterSession), nil
	case "unregister_session":
		session, err := sessionFrom(req)
		if err != nil {
			return nil, err
		}
		return c.encodeSessionWithHandle(CmdUnRegisterSession, session), nil
	case "read_tag":
		session, err := sessionFrom(req)
		if err != nil {
			return nil, err
		}
		return c.encodeReadTag(session, req.Address)
	default:
		return nil, fmt.Errorf("ethernetip: unknown function %q", req.Function)
	}
}

func (c *enipCodec) Decode(data []byte) (*kernel.Response, error) {
	if len(data) < 24 {
		return nil, fmt.Errorf("ethernetip: frame too short (%d bytes)", len(data))
	}
	cmd := binary.LittleEndian.Uint16(data[0:2])
	encLen := int(binary.LittleEndian.Uint16(data[2:4]))
	status := binary.LittleEndian.Uint32(data[8:12])
	session := binary.LittleEndian.Uint32(data[4:8])
	if encLen < 0 || len(data) < 24+encLen {
		return nil, fmt.Errorf("ethernetip: encapsulation length %d exceeds frame length %d", encLen, len(data))
	}

	meta := map[string]any{"command": int(cmd), "status": status, "session": session}
	if status != 0 {
		return nil, &kernel.ProtocolError{
			Code:    fmt.Sprintf("0x%08X", status),
			Message: fmt.Sprintf("encapsulation status 0x%08X for command 0x%04X", status, cmd),
			Raw:     data,
		}
	}
	if cmd == CmdRegisterSession {
		return &kernel.Response{Metadata: meta}, nil
	}

	return &kernel.Response{Data: data[24:], Metadata: meta}, nil
}

func (c *enipCodec) encodeSession(cmd uint16) []byte {
	hdr := make([]byte, 24)
	binary.LittleEndian.PutUint16(hdr[0:2], cmd)
	payload := []byte{0x01, 0x00, 0x00, 0x00} // protocol version 1, options 0
	binary.LittleEndian.PutUint16(hdr[2:4], uint16(len(payload)))
	return append(hdr, payload...)
}

func (c *enipCodec) encodeSessionWithHandle(cmd uint16, session uint32) []byte {
	hdr := make([]byte, 24)
	binary.LittleEndian.PutUint16(hdr[0:2], cmd)
	binary.LittleEndian.PutUint16(hdr[2:4], 0)
	binary.LittleEndian.PutUint32(hdr[4:8], session)
	return hdr
}

// encodeReadTag builds an unconnected explicit CIP Read Tag request inside a
// SendRRData encapsulation packet.
func (c *enipCodec) encodeReadTag(session uint32, tagName string) ([]byte, error) {
	if len(tagName) == 0 || len(tagName) > 255 {
		return nil, fmt.Errorf("ethernetip: invalid tag name length %d", len(tagName))
	}
	c.invokeID.Add(1)

	// CIP request: service(1) + path size in words(1) + ANSI extended symbolic
	// segment(0x91, len, name, pad to even) + element count uint16 LE(1).
	path := make([]byte, 0, 3+len(tagName)+1)
	path = append(path, CIPSegmentAnsiExt, byte(len(tagName)))
	path = append(path, tagName...)
	if len(tagName)%2 != 0 {
		path = append(path, 0x00)
	}
	cipReq := make([]byte, 0, 2+len(path)+2)
	cipReq = append(cipReq, CIPServiceReadTag, byte(len(path)/2))
	cipReq = append(cipReq, path...)
	cipReq = append(cipReq, 0x01, 0x00) // elements = 1 (uint16 LE)

	// Encap header(24) + interface handle(4) + timeout(2) + item count(2)
	// + null address item(4) + unconnected data item(4) + CIP.
	total := 40 + len(cipReq)
	payload := make([]byte, total)
	binary.LittleEndian.PutUint16(payload[0:2], CmdSendRRData)
	binary.LittleEndian.PutUint16(payload[2:4], uint16(total-24))
	binary.LittleEndian.PutUint32(payload[4:8], session)
	binary.LittleEndian.PutUint32(payload[24:28], 0) // interface handle
	binary.LittleEndian.PutUint16(payload[28:30], 0) // timeout
	binary.LittleEndian.PutUint16(payload[30:32], 2) // 2 CPF items
	binary.LittleEndian.PutUint16(payload[32:34], CIPItemNullAddress)
	binary.LittleEndian.PutUint16(payload[34:36], 0)
	binary.LittleEndian.PutUint16(payload[36:38], CIPItemUnconnected)
	binary.LittleEndian.PutUint16(payload[38:40], uint16(len(cipReq)))
	copy(payload[40:], cipReq)

	return payload, nil
}
