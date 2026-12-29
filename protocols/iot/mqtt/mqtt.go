// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package mqtt

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

type MqttProtocol struct{}

func New() *MqttProtocol                   { return &MqttProtocol{} }
func (p *MqttProtocol) Name() string       { return "mqtt" }
func (p *MqttProtocol) Variants() []string { return []string{"tcp", "ws", "tls", "wss"} }
func (p *MqttProtocol) DefaultPort() int   { return 1883 }

func (p *MqttProtocol) NewCodec(v string) (kernel.Codec, error) {
	switch v {
	case "tcp", "ws", "tls", "wss":
		return &mqttCodec{}, nil
	default:
		return nil, fmt.Errorf("mqtt: unsupported variant %q", v)
	}
}

type mqttCodec struct{}

func (c *mqttCodec) Encode(req *kernel.Request) ([]byte, error) {
	switch req.Function {
	case "connect":
		return c.encodeConnect(req)
	case "publish":
		return c.encodePublish(req)
	case "subscribe":
		return c.encodeSubscribe(req)
	case "pingreq":
		return []byte{0xC0, 0x00}, nil
	case "disconnect":
		return []byte{0xE0, 0x00}, nil
	default:
		return nil, fmt.Errorf("mqtt: unknown function %q", req.Function)
	}
}

func (c *mqttCodec) Decode(data []byte) (*kernel.Response, error) {
	if len(data) < 2 {
		return nil, fmt.Errorf("mqtt: frame too short")
	}
	msgType := data[0] >> 4
	switch msgType {
	case 2:
		return c.decodeConnack(data)
	case 3:
		return c.decodePublish(data)
	case 9:
		return c.decodeSuback(data)
	case 13:
		return &kernel.Response{Function: "pingresp"}, nil
	default:
		return &kernel.Response{Data: data}, nil
	}
}

// frameEnd returns the end offset of the current MQTT control packet using the
// remaining-length field at data[1:].
func frameEnd(data []byte) (bodyStart, end int, err error) {
	rem, n := decodeRemainingLength(data[1:])
	if n == 0 {
		return 0, 0, fmt.Errorf("mqtt: invalid remaining length")
	}
	bodyStart = 1 + n
	end = bodyStart + rem
	if end > len(data) {
		return 0, 0, fmt.Errorf("mqtt: truncated frame (need %d bytes, have %d)", end, len(data))
	}
	return bodyStart, end, nil
}

func (c *mqttCodec) decodeConnack(data []byte) (*kernel.Response, error) {
	bodyStart, end, err := frameEnd(data)
	if err != nil {
		return nil, err
	}
	if end-bodyStart < 2 {
		return nil, fmt.Errorf("mqtt: connack payload too short (%d bytes)", end-bodyStart)
	}
	if rc := data[bodyStart+1]; rc != 0 {
		return nil, &kernel.ProtocolError{
			Code:    fmt.Sprintf("%d", rc),
			Message: fmt.Sprintf("mqtt: connection refused (return code %d)", rc),
			Raw:     data[:end],
		}
	}
	return &kernel.Response{Function: "connack", Data: data[:end]}, nil
}

func (c *mqttCodec) decodeSuback(data []byte) (*kernel.Response, error) {
	bodyStart, end, err := frameEnd(data)
	if err != nil {
		return nil, err
	}
	if end-bodyStart < 3 {
		return nil, fmt.Errorf("mqtt: suback payload too short (%d bytes)", end-bodyStart)
	}
	for _, rc := range data[bodyStart+2 : end] {
		if rc == 0x80 {
			return nil, &kernel.ProtocolError{
				Code:    "0x80",
				Message: "mqtt: subscription rejected by broker",
				Raw:     data[:end],
			}
		}
	}
	return &kernel.Response{Function: "suback", Data: data[:end]}, nil
}

func (c *mqttCodec) encodeConnect(req *kernel.Request) ([]byte, error) {
	clientID := "goclient"
	if v, ok := req.Metadata["client_id"].(string); ok {
		clientID = v
	}
	keepAlive := uint16(60)
	if v, ok := req.Metadata["keep_alive"]; ok {
		n, ok := kernel.ToUint(v)
		if !ok || n > 0xFFFF {
			return nil, fmt.Errorf("mqtt: invalid keep_alive %v", v)
		}
		keepAlive = uint16(n)
	}
	username, hasUser := "", false
	if v, ok := req.Metadata["username"]; ok {
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("mqtt: invalid username %v", v)
		}
		username, hasUser = s, true
	}
	password, hasPass := "", false
	if v, ok := req.Metadata["password"]; ok {
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("mqtt: invalid password %v", v)
		}
		password, hasPass = s, true
	}
	if hasPass && !hasUser {
		return nil, fmt.Errorf("mqtt: password requires username")
	}

	connectFlags := byte(0x02) // clean session
	if hasUser {
		connectFlags |= 0x80
	}
	if hasPass {
		connectFlags |= 0x40
	}

	buf := &bytes.Buffer{}
	buf.WriteByte(0x10)
	payload := &bytes.Buffer{}
	if err := writeString(payload, "MQTT"); err != nil {
		return nil, err
	}
	payload.WriteByte(4)
	payload.WriteByte(connectFlags)
	binary.Write(payload, binary.BigEndian, keepAlive)
	if err := writeString(payload, clientID); err != nil {
		return nil, err
	}
	if hasUser {
		if err := writeString(payload, username); err != nil {
			return nil, err
		}
	}
	if hasPass {
		if err := writeString(payload, password); err != nil {
			return nil, err
		}
	}
	encodeRemainingLength(buf, payload.Len())
	buf.Write(payload.Bytes())
	return buf.Bytes(), nil
}

func (c *mqttCodec) encodePublish(req *kernel.Request) ([]byte, error) {
	buf := &bytes.Buffer{}
	buf.WriteByte(0x30)
	payload := &bytes.Buffer{}
	if err := writeString(payload, req.Address); err != nil {
		return nil, err
	}
	payload.Write(req.Data)
	encodeRemainingLength(buf, payload.Len())
	buf.Write(payload.Bytes())
	return buf.Bytes(), nil
}

func (c *mqttCodec) encodeSubscribe(req *kernel.Request) ([]byte, error) {
	buf := &bytes.Buffer{}
	buf.WriteByte(0x82)
	payload := &bytes.Buffer{}
	binary.Write(payload, binary.BigEndian, uint16(1))
	if err := writeString(payload, req.Address); err != nil {
		return nil, err
	}
	payload.WriteByte(0)
	encodeRemainingLength(buf, payload.Len())
	buf.Write(payload.Bytes())
	return buf.Bytes(), nil
}

func (c *mqttCodec) decodePublish(data []byte) (*kernel.Response, error) {
	qos := (data[0] >> 1) & 0x03
	bodyStart, end, err := frameEnd(data)
	if err != nil {
		return nil, err
	}
	offset := bodyStart
	if offset+2 > end {
		return nil, fmt.Errorf("mqtt: publish frame too short for topic length")
	}
	topicLen := int(data[offset])<<8 | int(data[offset+1])
	offset += 2
	if offset+topicLen > end {
		return nil, fmt.Errorf("mqtt: publish frame truncated at topic")
	}
	topic := string(data[offset : offset+topicLen])
	offset += topicLen
	meta := map[string]any{"qos": int(qos)}
	if qos > 0 {
		if offset+2 > end {
			return nil, fmt.Errorf("mqtt: publish frame too short for packet id")
		}
		meta["packet_id"] = binary.BigEndian.Uint16(data[offset : offset+2])
		offset += 2
	}
	return &kernel.Response{Function: "publish", Address: topic, Data: data[offset:end], Metadata: meta}, nil
}

func encodeRemainingLength(w io.Writer, n int) {
	for {
		b := byte(n % 128)
		n /= 128
		if n > 0 {
			b |= 0x80
		}
		w.(*bytes.Buffer).WriteByte(b)
		if n == 0 {
			break
		}
	}
}

func decodeRemainingLength(data []byte) (int, int) {
	var length, multiplier int
	for i, b := range data {
		if i >= 4 { // MQTT remaining length is at most 4 bytes
			return 0, 0
		}
		length += int(b&0x7F) << multiplier
		if b&0x80 == 0 {
			return length, i + 1
		}
		multiplier += 7
	}
	return 0, 0
}

func writeString(w io.Writer, s string) error {
	if len(s) > 0xFFFF {
		return fmt.Errorf("mqtt: string too long (%d bytes)", len(s))
	}
	if err := binary.Write(w, binary.BigEndian, uint16(len(s))); err != nil {
		return err
	}
	_, err := w.Write([]byte(s))
	return err
}
