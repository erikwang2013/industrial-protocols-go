// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package iec61850

import (
	"fmt"
	"sync/atomic"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

const (
	ServiceInitiate = 0xA8
	ServiceConclude = 0xA9
	ServiceRead     = 0xA4
	ServiceWrite    = 0xA5

	TagBool          = 0x83
	TagInteger       = 0x85
	TagUnsigned      = 0x86
	TagFloat         = 0x87
	TagVisibleString = 0x8A
	TagOctetString   = 0x89
	TagStruct        = 0xA2
)

type Iec61850Protocol struct{}

func New() *Iec61850Protocol                   { return &Iec61850Protocol{} }
func (p *Iec61850Protocol) Name() string       { return "iec61850" }
func (p *Iec61850Protocol) Variants() []string { return []string{"mms"} }
func (p *Iec61850Protocol) DefaultPort() int   { return 102 }

func (p *Iec61850Protocol) NewCodec(v string) (kernel.Codec, error) {
	if v != "mms" {
		return nil, fmt.Errorf("iec61850: unsupported variant %q", v)
	}
	return &iecCodec{}, nil
}

type iecCodec struct{ invokeID atomic.Uint32 }

func (c *iecCodec) nextInvokeID() byte {
	return byte(c.invokeID.Add(1))
}

func (c *iecCodec) Encode(req *kernel.Request) ([]byte, error) {
	switch req.Function {
	case "initiate":
		return c.encodeInitiate()
	case "conclude":
		return c.encodeConclude()
	case "read":
		return c.encodeRead(req.Address)
	case "write":
		return c.encodeWrite(req)
	default:
		return nil, fmt.Errorf("iec61850: unknown function %q", req.Function)
	}
}

func (c *iecCodec) Decode(data []byte) (*kernel.Response, error) {
	if len(data) < 2 {
		return nil, fmt.Errorf("iec61850: frame too short")
	}

	tag := data[0]
	switch tag {
	case 0xA2: // Initiate Response
		return &kernel.Response{Function: "initiate_response", Data: data}, nil
	case 0xA3: // Conclude Response
		return &kernel.Response{Function: "conclude_response", Data: data}, nil
	case 0xA4: // Read Response
		length, hdrLen, err := readBERLength(data[1:])
		if err != nil {
			return nil, err
		}
		end := 1 + hdrLen + length
		if len(data) < end {
			return nil, fmt.Errorf("iec61850: read response truncated")
		}
		value, err := decodeValue(data[1+hdrLen : end])
		if err != nil {
			return nil, err
		}
		return &kernel.Response{Function: "read_response", Data: value}, nil
	default:
		return &kernel.Response{Data: data, Metadata: map[string]any{"tag": int(tag)}}, nil
	}
}

func (c *iecCodec) encodeInitiate() ([]byte, error) {
	// InitiateRequestPDU = 0xA8 (initiate-RequestPDU) + length + InitRequestDetail
	detail := []byte{0x80, 0x01, 50, 0x81, 0x01, 50, 0x82, 0x01, 50} // proposed MMS version
	content := append([]byte{0x02}, appendBERLength(nil, len(detail))...)
	content = append(content, detail...)
	pdu := append([]byte{0xA8}, appendBERLength(nil, len(content))...)
	pdu = append(pdu, content...)
	return pdu, nil
}

func (c *iecCodec) encodeConclude() ([]byte, error) {
	return []byte{0xA9, 0x02, 0x80, 0x00}, nil
}

func (c *iecCodec) encodeRead(name string) ([]byte, error) {
	// Read Request = 0xA4 + len + invokeID + variableSpec
	invokeID := c.nextInvokeID()
	nameBytes := encodeVisibleString(name)
	inner := append([]byte{0x02}, appendBERLength(nil, len(nameBytes))...)
	inner = append(inner, nameBytes...)
	varSpec := append([]byte{0x0C}, appendBERLength(nil, len(inner))...)
	varSpec = append(varSpec, inner...)

	content := append([]byte{invokeID}, varSpec...)
	pdu := append([]byte{0xA4}, appendBERLength(nil, len(content))...)
	pdu = append(pdu, content...)
	return pdu, nil
}

func (c *iecCodec) encodeWrite(req *kernel.Request) ([]byte, error) {
	// Write Request = 0xA5 + len + invokeID + variableSpec + value
	invokeID := c.nextInvokeID()
	nameBytes := encodeVisibleString(req.Address)
	varSpec := append([]byte{0x02}, appendBERLength(nil, len(nameBytes))...)
	varSpec = append(varSpec, nameBytes...)
	value := encodeValue(req.Data)

	content := append([]byte{invokeID}, varSpec...)
	content = append(content, value...)
	pdu := append([]byte{0xA5}, appendBERLength(nil, len(content))...)
	pdu = append(pdu, content...)
	return pdu, nil
}

func encodeVisibleString(s string) []byte {
	result := append([]byte{TagVisibleString}, appendBERLength(nil, len(s))...)
	return append(result, []byte(s)...)
}

func encodeValue(data []byte) []byte {
	if len(data) == 0 {
		return []byte{TagBool, 1, 0}
	}
	if len(data) == 1 {
		return []byte{TagInteger, 1, data[0]}
	}
	if len(data) <= 4 {
		result := append([]byte{TagUnsigned}, appendBERLength(nil, len(data))...)
		return append(result, data...)
	}
	result := append([]byte{TagOctetString}, appendBERLength(nil, len(data))...)
	return append(result, data...)
}

func decodeValue(data []byte) ([]byte, error) {
	if len(data) < 2 {
		return nil, fmt.Errorf("iec61850: value too short")
	}
	tag := data[0]
	length, hdrLen, err := readBERLength(data[1:])
	if err != nil {
		return nil, fmt.Errorf("iec61850: value length: %w", err)
	}
	start := 1 + hdrLen
	end := start + length
	if len(data) < end {
		return nil, fmt.Errorf("iec61850: value truncated")
	}
	switch tag {
	case TagBool, TagInteger, TagUnsigned, TagOctetString, TagVisibleString:
		return data[start:end], nil
	case TagFloat:
		if length != 4 {
			return nil, fmt.Errorf("iec61850: float value length %d, want 4", length)
		}
		buf := make([]byte, 4)
		copy(buf, data[start:end])
		return buf, nil
	}
	return data[start:end], nil
}

// appendBERLength appends length in ASN.1 BER definite form (short or long).
func appendBERLength(dst []byte, n int) []byte {
	if n < 0x80 {
		return append(dst, byte(n))
	}
	var tmp [4]byte
	i := len(tmp)
	for v := n; v > 0; v >>= 8 {
		i--
		tmp[i] = byte(v)
	}
	dst = append(dst, byte(0x80|(len(tmp)-i)))
	return append(dst, tmp[i:]...)
}

// readBERLength parses an ASN.1 BER definite length; indefinite length and
// lengths wider than 4 bytes are rejected.
func readBERLength(data []byte) (length, headerLen int, err error) {
	if len(data) == 0 {
		return 0, 0, fmt.Errorf("iec61850: missing BER length")
	}
	b := data[0]
	if b < 0x80 {
		return int(b), 1, nil
	}
	numBytes := int(b & 0x7F)
	if numBytes == 0 {
		return 0, 0, fmt.Errorf("iec61850: indefinite BER length not supported")
	}
	if numBytes > 4 {
		return 0, 0, fmt.Errorf("iec61850: BER length too wide (%d bytes)", numBytes)
	}
	if len(data) < 1+numBytes {
		return 0, 0, fmt.Errorf("iec61850: truncated BER length")
	}
	for i := 0; i < numBytes; i++ {
		length = length<<8 | int(data[1+i])
	}
	return length, 1 + numBytes, nil
}
