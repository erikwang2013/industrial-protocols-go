// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package opcua

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"sync/atomic"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

const securityPolicyNone = "http://opcfoundation.org/UA/SecurityPolicy#None"

type OpcuaProtocol struct{}

func New() *OpcuaProtocol                   { return &OpcuaProtocol{} }
func (p *OpcuaProtocol) Name() string       { return "opcua" }
func (p *OpcuaProtocol) Variants() []string { return []string{"binary"} }
func (p *OpcuaProtocol) DefaultPort() int   { return 4840 }

func (p *OpcuaProtocol) NewCodec(v string) (kernel.Codec, error) {
	if v != "binary" {
		return nil, fmt.Errorf("opcua: unsupported variant %q", v)
	}
	return &opcuaCodec{}, nil
}

type opcuaCodec struct{ seq atomic.Uint32 }

func (c *opcuaCodec) Encode(req *kernel.Request) ([]byte, error) {
	switch req.Function {
	case "hel":
		return c.encodeHello(req)
	case "open_secure_channel":
		return c.encodeOpenSecureChannel()
	default:
		return nil, fmt.Errorf("opcua: unknown function %q", req.Function)
	}
}

func (c *opcuaCodec) Decode(data []byte) (*kernel.Response, error) {
	if len(data) < 8 {
		return nil, fmt.Errorf("opcua: frame too short (%d bytes)", len(data))
	}
	msgType := string(data[:3])
	switch msgType {
	case "HEL", "ACK", "OPN":
		size := int(binary.LittleEndian.Uint32(data[4:8]))
		if size < 8 || size > len(data) {
			return nil, fmt.Errorf("opcua: invalid message size %d (frame %d)", size, len(data))
		}
		frame := data[:size]
		meta := map[string]any{
			"message_type": msgType,
			"chunk_type":   string(data[3:4]),
		}
		switch msgType {
		case "HEL":
			meta["function"] = "hello"
		case "ACK":
			meta["function"] = "ack"
		case "OPN":
			if err := parseOpenResponse(frame, meta); err != nil {
				return nil, err
			}
			meta["function"] = "open_response"
		}
		return &kernel.Response{Data: frame, Metadata: meta}, nil
	default:
		return &kernel.Response{Data: data}, nil
	}
}

// parseOpenResponse parses the OPN message header: SecureChannelId,
// AsymmetricSecurityHeader and SequenceHeader.
func parseOpenResponse(frame []byte, meta map[string]any) error {
	pos := 8
	if pos+4 > len(frame) {
		return fmt.Errorf("opcua: OPN missing secure channel id")
	}
	meta["secure_channel_id"] = binary.LittleEndian.Uint32(frame[pos : pos+4])
	pos += 4

	policy, next, err := readUAString(frame, pos)
	if err != nil {
		return fmt.Errorf("opcua: OPN security policy: %w", err)
	}
	meta["security_policy_uri"] = policy
	pos = next

	if pos, err = skipUAString(frame, pos); err != nil {
		return fmt.Errorf("opcua: OPN sender certificate: %w", err)
	}
	if pos, err = skipUAString(frame, pos); err != nil {
		return fmt.Errorf("opcua: OPN receiver thumbprint: %w", err)
	}
	if pos+8 > len(frame) {
		return fmt.Errorf("opcua: OPN missing sequence header")
	}
	meta["sequence_number"] = binary.LittleEndian.Uint32(frame[pos : pos+4])
	meta["request_id"] = binary.LittleEndian.Uint32(frame[pos+4 : pos+8])
	return nil
}

func readUAString(data []byte, pos int) (string, int, error) {
	if pos+4 > len(data) {
		return "", pos, fmt.Errorf("truncated string length")
	}
	n := int32(binary.LittleEndian.Uint32(data[pos : pos+4]))
	pos += 4
	if n < 0 {
		return "", pos, nil
	}
	if int(n) > len(data)-pos {
		return "", pos, fmt.Errorf("string length %d exceeds remaining %d bytes", n, len(data)-pos)
	}
	return string(data[pos : pos+int(n)]), pos + int(n), nil
}

func skipUAString(data []byte, pos int) (int, error) {
	if pos+4 > len(data) {
		return pos, fmt.Errorf("truncated bytes length")
	}
	n := int32(binary.LittleEndian.Uint32(data[pos : pos+4]))
	pos += 4
	if n == -1 {
		return pos, nil
	}
	if n < 0 || int(n) > len(data)-pos {
		return pos, fmt.Errorf("invalid byte string length %d", n)
	}
	return pos + int(n), nil
}

func (c *opcuaCodec) encodeHello(req *kernel.Request) ([]byte, error) {
	endpoint := "opc.tcp://localhost:4840"
	if v, ok := req.Metadata["endpoint"].(string); ok {
		endpoint = v
	}
	buf := &bytes.Buffer{}
	buf.WriteString("HEL")
	buf.WriteByte('F')
	sizePos := buf.Len() // 消息长度字段位于偏移 4
	binary.Write(buf, binary.LittleEndian, uint32(0))
	binary.Write(buf, binary.LittleEndian, uint32(0))
	binary.Write(buf, binary.LittleEndian, uint32(0))
	binary.Write(buf, binary.LittleEndian, uint32(65536))
	binary.Write(buf, binary.LittleEndian, uint32(65536))
	binary.Write(buf, binary.LittleEndian, uint32(0))
	binary.Write(buf, binary.LittleEndian, uint32(0))
	binary.Write(buf, binary.LittleEndian, int32(len(endpoint)))
	buf.WriteString(endpoint)
	raw := buf.Bytes()
	binary.LittleEndian.PutUint32(raw[sizePos:], uint32(len(raw)))
	return raw, nil
}

func (c *opcuaCodec) encodeOpenSecureChannel() ([]byte, error) {
	buf := make([]byte, 0, 132)
	buf = append(buf, "OPNF"...)
	buf = appendU32(buf, 0) // message size placeholder (offset 4)
	buf = appendU32(buf, 0) // secure channel id

	// AsymmetricSecurityHeader: policy None, null sender cert / receiver thumbprint.
	buf = appendString(buf, securityPolicyNone)
	buf = appendU32(buf, 0xFFFFFFFF) // SenderCertificate null (-1)
	buf = appendU32(buf, 0xFFFFFFFF) // ReceiverCertificateThumbprint null (-1)

	// SequenceHeader.
	seq := c.seq.Add(1)
	buf = appendU32(buf, seq)
	buf = appendU32(buf, seq)

	// OpenSecureChannelRequest TypeId i=446, FourByte NodeId encoding.
	buf = append(buf, 0x01, 0x00, 0xBE, 0x01)

	// RequestHeader: null authToken, zero timestamp/handle/diagnostics,
	// null auditEntryId, zero timeout, null additionalHeader ExtensionObject.
	buf = append(buf, 0x00, 0x00)       // Null NodeId (TwoByte 0:0)
	buf = appendU64(buf, 0)             // timestamp
	buf = appendU32(buf, 0)             // requestHandle
	buf = appendU32(buf, 0)             // returnDiagnostics
	buf = appendU32(buf, 0xFFFFFFFF)    // auditEntryId null
	buf = appendU32(buf, 0)             // timeoutHint
	buf = append(buf, 0x00, 0x00, 0x00) // null ExtensionObject (NodeId + encoding 0)

	// OpenSecureChannelRequest body.
	buf = appendU32(buf, 0)          // clientProtocolVersion
	buf = appendU32(buf, 0)          // requestType Issue
	buf = appendU32(buf, 1)          // securityMode None
	buf = appendU32(buf, 0xFFFFFFFF) // clientNonce null
	buf = appendU32(buf, 3600000)    // requestedLifetime

	binary.LittleEndian.PutUint32(buf[4:8], uint32(len(buf)))
	return buf, nil
}

func appendU32(b []byte, v uint32) []byte {
	var tmp [4]byte
	binary.LittleEndian.PutUint32(tmp[:], v)
	return append(b, tmp[:]...)
}

func appendU64(b []byte, v uint64) []byte {
	var tmp [8]byte
	binary.LittleEndian.PutUint64(tmp[:], v)
	return append(b, tmp[:]...)
}

func appendString(b []byte, s string) []byte {
	b = appendU32(b, uint32(len(s)))
	return append(b, s...)
}
