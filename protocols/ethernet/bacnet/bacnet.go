// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package bacnet

import (
	"encoding/binary"
	"fmt"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

const (
	// BVLC header: type(1) + function(1) + length(2, includes the 4-byte header).
	BVLCType              = 0x81
	BVLCFunctionUnicast   = 0x0B // Original-Unicast-NPDU
	BVLCFunctionBroadcast = 0x0C // Original-Broadcast-NPDU

	// Deprecated aliases kept for source compatibility.
	BVLCTypeOrigUnicast   = BVLCType
	BVLCTypeOrigBroadcast = BVLCType
	BVLCFunctionLength    = BVLCFunctionUnicast

	APDUTypeConfirmedReq   = 0x00
	APDUTypeUnconfirmedReq = 0x10

	ServiceWhoIs        = 8
	ServiceIAm          = 0
	ServiceReadProperty = 12
)

type BacnetProtocol struct{}

func New() *BacnetProtocol                   { return &BacnetProtocol{} }
func (p *BacnetProtocol) Name() string       { return "bacnet" }
func (p *BacnetProtocol) Variants() []string { return []string{"ip"} }
func (p *BacnetProtocol) DefaultPort() int   { return 47808 }

func (p *BacnetProtocol) NewCodec(v string) (kernel.Codec, error) {
	if v != "ip" {
		return nil, fmt.Errorf("bacnet: unsupported variant %q", v)
	}
	return &bacnetCodec{}, nil
}

type bacnetCodec struct{}

func (c *bacnetCodec) Encode(req *kernel.Request) ([]byte, error) {
	switch req.Function {
	case "who_is":
		return c.encodeWhoIs()
	case "read_property":
		return c.encodeReadProperty(req)
	default:
		return c.encodeWhoIs()
	}
}

func (c *bacnetCodec) Decode(data []byte) (*kernel.Response, error) {
	if len(data) < 6 {
		return nil, fmt.Errorf("bacnet: frame too short (%d bytes)", len(data))
	}
	if data[0] != BVLCType {
		return nil, fmt.Errorf("bacnet: unsupported BVLC type 0x%02X", data[0])
	}
	bvlcLen := int(binary.BigEndian.Uint16(data[2:4]))
	if bvlcLen < 4 || bvlcLen > len(data) {
		return nil, fmt.Errorf("bacnet: BVLC length %d exceeds frame length %d", bvlcLen, len(data))
	}
	frame := data[:bvlcLen]
	npdu := frame[4:]
	if len(npdu) < 2 {
		return nil, fmt.Errorf("bacnet: NPDU too short")
	}
	apduStart, err := npduAPDUOffset(npdu)
	if err != nil {
		return nil, err
	}
	apdu := npdu[apduStart:]

	metadata := map[string]any{"bvlc_type": data[0], "bvlc_function": int(data[1])}

	if len(apdu) >= 2 {
		apduType := apdu[0] >> 4
		service := apdu[1]
		metadata["apdu_type"] = int(apduType)
		metadata["service"] = int(service)
	}

	return &kernel.Response{Data: frame, Metadata: metadata}, nil
}

// npduAPDUOffset returns the offset of the APDU inside npdu, skipping the
// variable-length destination and source specifier fields.
func npduAPDUOffset(npdu []byte) (int, error) {
	control := npdu[1]
	pos := 2
	if control&0x20 != 0 { // DNET(2) + DLEN(1) + DADR(DLEN) + hop count(1)
		if len(npdu) < pos+3 {
			return 0, fmt.Errorf("bacnet: NPDU too short for destination")
		}
		dlen := int(npdu[pos+2])
		pos += 3 + dlen + 1
		if len(npdu) < pos {
			return 0, fmt.Errorf("bacnet: NPDU destination truncated")
		}
	}
	if control&0x10 != 0 { // SNET(2) + SLEN(1) + SADR(SLEN)
		if len(npdu) < pos+3 {
			return 0, fmt.Errorf("bacnet: NPDU too short for source")
		}
		slen := int(npdu[pos+2])
		pos += 3 + slen
		if len(npdu) < pos {
			return 0, fmt.Errorf("bacnet: NPDU source truncated")
		}
	}
	return pos, nil
}

func (c *bacnetCodec) encodeWhoIs() ([]byte, error) {
	// BVLC: type(1) + function(1) + length(2)
	// NPDU: version(1) + control(1)
	// APDU: type+flags(1) = 0x10 (unconfirmed), service(1) = 8 (Who-Is)
	buf := make([]byte, 8)
	buf[0] = BVLCType
	buf[1] = BVLCFunctionBroadcast
	binary.BigEndian.PutUint16(buf[2:4], uint16(len(buf))) // includes BVLC header
	buf[4] = 0x01                                          // NPDU version
	buf[5] = 0x00                                          // NPDU control
	buf[6] = 0x10                                          // APDU: unconfirmed request
	buf[7] = ServiceWhoIs
	return buf, nil
}

func (c *bacnetCodec) encodeReadProperty(req *kernel.Request) ([]byte, error) {
	objType := uint64(0)
	objInstance := uint64(0)
	propID := uint64(8) // Present Value

	if v, ok := req.Metadata["object_type"]; ok {
		n, ok := kernel.ToUint(v)
		if !ok || n > 0x3FF {
			return nil, fmt.Errorf("bacnet: invalid object_type %v", v)
		}
		objType = n
	}
	if v, ok := req.Metadata["object_instance"]; ok {
		n, ok := kernel.ToUint(v)
		if !ok || n > 0x3FFFFF {
			return nil, fmt.Errorf("bacnet: invalid object_instance %v", v)
		}
		objInstance = n
	}
	if v, ok := req.Metadata["property_id"]; ok {
		n, ok := kernel.ToUint(v)
		if !ok || n > 0x3FFFFF {
			return nil, fmt.Errorf("bacnet: invalid property_id %v", v)
		}
		propID = n
	}

	// BVLC(4) + NPDU(2) + APDU: type(1) + maxSegments(1) + invokeID(1) + service(1)
	// + objectID(4) + propID(4)
	buf := make([]byte, 18)
	buf[0] = BVLCType
	buf[1] = BVLCFunctionUnicast
	binary.BigEndian.PutUint16(buf[2:4], uint16(len(buf)))
	buf[4] = 0x01 // NPDU version
	buf[5] = 0x00
	buf[6] = APDUTypeConfirmedReq // confirmed request
	buf[7] = 0x00                 // max segments + max ADPU
	buf[8] = 1                    // invoke ID
	buf[9] = ServiceReadProperty
	// Object ID: 10 bits type + 22 bits instance
	objID := (uint32(objType)&0x3FF)<<22 | (uint32(objInstance) & 0x3FFFFF)
	binary.BigEndian.PutUint32(buf[10:14], objID)
	binary.BigEndian.PutUint32(buf[14:18], uint32(propID))
	return buf, nil
}
