// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package profinet

import (
	"encoding/binary"
	"fmt"
	"math"
	"net"
	"sync/atomic"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

const (
	FrameIDDCPIdentify = 0xFEFD
	FrameIDDCPSet      = 0xFEFE
	FrameIDRecordData  = 0xFEFC

	ServiceIDIdentify = 5
	ServiceIDSet      = 4

	ServiceTypeRequest  = 0
	ServiceTypeResponse = 1
)

type ProfinetProtocol struct{}

func New() *ProfinetProtocol { return &ProfinetProtocol{} }

func (p *ProfinetProtocol) Name() string       { return "profinet" }
func (p *ProfinetProtocol) Variants() []string { return []string{"nrt"} }
func (p *ProfinetProtocol) DefaultPort() int   { return 34964 }

func (p *ProfinetProtocol) NewCodec(v string) (kernel.Codec, error) {
	if v != "nrt" {
		return nil, fmt.Errorf("profinet: unsupported variant %q", v)
	}
	c := &pnCodec{}
	c.xid.Store(1)
	return c, nil
}

type pnCodec struct{ xid atomic.Uint32 }

func (c *pnCodec) Encode(req *kernel.Request) ([]byte, error) {
	switch req.Function {
	case "dcp_identify":
		return c.encodeDCP(FrameIDDCPIdentify, ServiceIDIdentify, nil)
	case "dcp_set":
		name := ""
		ip := ""
		if v, ok := req.Metadata["device_name"].(string); ok {
			name = v
		}
		if v, ok := req.Metadata["ip_address"].(string); ok {
			ip = v
		}
		return c.encodeDCPSet(name, ip)
	case "record_read":
		return c.encodeRecordRead(req)
	default:
		return nil, fmt.Errorf("profinet: unknown function %q", req.Function)
	}
}

func (c *pnCodec) Decode(data []byte) (*kernel.Response, error) {
	if len(data) < 10 {
		return nil, fmt.Errorf("profinet: frame too short (%d bytes)", len(data))
	}
	frameID := binary.BigEndian.Uint16(data[0:2])
	serviceID := data[2]
	serviceType := data[3]
	xid := binary.BigEndian.Uint32(data[4:8])
	blockLen := binary.BigEndian.Uint16(data[8:10])
	if len(data) < 10+int(blockLen) {
		return nil, fmt.Errorf("profinet: block length %d exceeds frame length %d", blockLen, len(data))
	}
	blocks := data[10 : 10+blockLen]

	return &kernel.Response{
		Data: blocks,
		Metadata: map[string]any{
			"frame_id":     int(frameID),
			"service_id":   int(serviceID),
			"service_type": int(serviceType),
			"xid":          xid,
		},
	}, nil
}

func (c *pnCodec) encodeDCP(frameID uint16, serviceID byte, blocks []byte) ([]byte, error) {
	if len(blocks) > 0xFFFF {
		return nil, fmt.Errorf("profinet: DCP blocks length %d exceeds uint16", len(blocks))
	}
	hdr := make([]byte, 10)
	binary.BigEndian.PutUint16(hdr[0:2], frameID)
	hdr[2] = serviceID
	hdr[3] = ServiceTypeRequest
	binary.BigEndian.PutUint32(hdr[4:8], c.xid.Add(1))
	binary.BigEndian.PutUint16(hdr[8:10], uint16(len(blocks)))
	return append(hdr, blocks...), nil
}

func (c *pnCodec) encodeDCPSet(name, ip string) ([]byte, error) {
	nameBlock := buildNameBlock(name)
	if len(nameBlock) > 0xFFFF {
		return nil, fmt.Errorf("profinet: device name too long (%d bytes)", len(name))
	}
	ipBlock, err := buildIPBlock(ip)
	if err != nil {
		return nil, err
	}
	// DCP Set with NameOfStation and IPParameter blocks.
	blocks := append(nameBlock, ipBlock...)
	return c.encodeDCP(FrameIDDCPSet, ServiceIDSet, blocks)
}

func (c *pnCodec) encodeRecordRead(req *kernel.Request) ([]byte, error) {
	// Simplified RecordDataRead
	index := uint32(0)
	if v, ok := req.Metadata["index"]; ok {
		n, ok := kernel.ToUint(v)
		if !ok || n > math.MaxUint32 {
			return nil, fmt.Errorf("profinet: invalid index %v", v)
		}
		index = uint32(n)
	}
	hdr := make([]byte, 10)
	binary.BigEndian.PutUint16(hdr[0:2], FrameIDRecordData)
	hdr[2] = 0x01 // RecordDataRead
	hdr[3] = ServiceTypeRequest
	binary.BigEndian.PutUint32(hdr[4:8], c.xid.Add(1))
	payload := make([]byte, 6)
	binary.BigEndian.PutUint32(payload[2:6], index)
	binary.BigEndian.PutUint16(hdr[8:10], uint16(len(payload)))
	return append(hdr, payload...), nil
}

// buildNameBlock builds a DCP NameOfStation block: Option 0x02, Suboption 0x01,
// BlockLength = 2 + len(name), BlockInfo 0x0001, then the name.
func buildNameBlock(name string) []byte {
	if name == "" {
		name = "device"
	}
	block := []byte{0x02, 0x01, 0x00, 0x00, 0x00, 0x01}
	binary.BigEndian.PutUint16(block[2:4], uint16(2+len(name)))
	return append(block, []byte(name)...)
}

// buildIPBlock builds a DCP IPParameter block: Option 0x01, Suboption 0x02,
// BlockLength = 14 (BlockInfo + 12 address bytes), BlockInfo 0x0001, then
// IP, subnet mask (255.255.255.0) and gateway (a.b.c.1).
func buildIPBlock(ip string) ([]byte, error) {
	block := []byte{0x01, 0x02, 0x00, 0x0E, 0x00, 0x01}
	if ip == "" {
		return append(block, make([]byte, 12)...), nil
	}
	v4 := net.ParseIP(ip).To4()
	if v4 == nil {
		return nil, fmt.Errorf("profinet: invalid IPv4 address %q", ip)
	}
	block = append(block, v4[0], v4[1], v4[2], v4[3])
	block = append(block, 0xFF, 0xFF, 0xFF, 0x00)    // subnet 255.255.255.0
	block = append(block, v4[0], v4[1], v4[2], 0x01) // gateway
	return block, nil
}
