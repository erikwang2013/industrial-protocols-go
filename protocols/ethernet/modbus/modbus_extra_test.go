// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package modbus

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
)

func TestExtraParseAddr(t *testing.T) {
	tests := []struct {
		in   string
		want uint16
	}{
		{"40001", 40001},
		{"12", 12},
		{"0", 0},
	}
	for _, tt := range tests {
		if got, err := parseAddr(tt.in); err != nil || got != tt.want {
			t.Errorf("parseAddr(%q) = %d, %v, want %d", tt.in, got, err, tt.want)
		}
	}
	for _, in := range []string{"0x10", "abc", "", "-1", "65536", " 1"} {
		if _, err := parseAddr(in); err == nil {
			t.Errorf("parseAddr(%q) expected error", in)
		}
	}
}

func TestExtraDecodePDUByteCountPanic(t *testing.T) {
	// Regression: decodePDU used to panic on pdu[2:2+pdu[1]] when the byte
	// count exceeded the PDU; it must return an error instead.
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("decodePDU panicked on byte-count overflow: %v", r)
		}
	}()
	c, _ := NewCodec("tcp")
	// FC=3, byte count=0x0A but only 2 data bytes follow.
	frame := []byte{0x00, 0x01, 0x00, 0x00, 0x00, 0x05, 0x01, 0x03, 0x0A, 0x01, 0x02}
	if _, err := c.Decode(frame); err == nil {
		t.Fatal("expected error for byte count exceeding PDU length")
	}
}

func TestExtraDecodePDUExceptionIndexPanic(t *testing.T) {
	// Regression: a 1-byte exception PDU (0x81) used to panic at pdu[1];
	// it must return an error instead.
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("decodePDU panicked on 1-byte exception PDU: %v", r)
		}
	}()
	c, _ := NewCodec("tcp")
	frame := []byte{0x00, 0x01, 0x00, 0x00, 0x00, 0x02, 0x01, 0x81, 0x00}
	if _, err := c.Decode(frame); err == nil {
		t.Fatal("expected error for 1-byte exception PDU")
	}
}

func TestExtraTCPLengthField(t *testing.T) {
	c, _ := NewCodec("tcp")
	// LEN=7: UID + 6-byte PDU (FC=3, byte count 4, data 00 0A 00 14).
	frame := []byte{0x00, 0x02, 0x00, 0x00, 0x00, 0x07, 0x05, 0x03, 0x04, 0x00, 0x0A, 0x00, 0x14}
	resp, err := c.Decode(frame)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Data) != 4 || resp.Data[0] != 0x00 || resp.Data[1] != 0x0A {
		t.Errorf("data = %v, want [00 0A 00 14]", resp.Data)
	}
	// LEN=6 but frame too short: mismatch.
	if _, err := c.Decode(frame[:10]); err == nil {
		t.Error("expected error for length mismatch")
	}
	// LEN < 2 (no PDU): rejected.
	if _, err := c.Decode([]byte{0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x01, 0x03, 0x00}); err == nil {
		t.Error("expected error for length < 2")
	}
}

func TestExtraTransactionIncrements(t *testing.T) {
	c, _ := NewCodec("tcp")
	req := &kernel.Request{Function: "read_coils", Address: "0", Count: 8}
	raw1, _ := c.Encode(req)
	raw2, _ := c.Encode(req)
	if id1, id2 := binary.BigEndian.Uint16(raw1[0:2]), binary.BigEndian.Uint16(raw2[0:2]); id2 != id1+1 {
		t.Errorf("transaction id went %d -> %d, want increment", id1, id2)
	}
}

func TestExtraRTUCRCVerification(t *testing.T) {
	// decodeRTU must verify the trailing CRC.
	c, _ := NewCodec("rtu")
	frame := []byte{0x01, 0x03, 0x04, 0x00, 0x0A, 0x00, 0x14}
	crc := crc16(frame)
	frame = append(frame, byte(crc), byte(crc>>8))
	resp, err := c.Decode(frame)
	if err != nil {
		t.Fatalf("valid RTU frame rejected: %v", err)
	}
	if len(resp.Data) != 4 || resp.Data[0] != 0x00 || resp.Data[1] != 0x0A {
		t.Errorf("data = %v, want [00 0A 00 14]", resp.Data)
	}
	frame[len(frame)-1] ^= 0xFF // corrupt CRC
	if _, err := c.Decode(frame); err == nil {
		t.Fatal("expected error for corrupt RTU CRC")
	}
}

func TestExtraWriteSingleCoilOff(t *testing.T) {
	c, _ := NewCodec("tcp")
	raw, _ := c.Encode(&kernel.Request{Function: "write_single_coil", Address: "10", Data: []byte{0x00}})
	if raw[10] != 0x00 || raw[11] != 0x00 {
		t.Errorf("coil OFF = %02X%02X, want 0000", raw[10], raw[11])
	}
}

func TestExtraDecodeUnknownFunction(t *testing.T) {
	c, _ := NewCodec("tcp")
	// LEN=2, UID=0, PDU = [0x2B]: unknown function passes raw PDU through.
	frame := []byte{0x00, 0x01, 0x00, 0x00, 0x00, 0x02, 0x00, 0x2B, 0x00}
	resp, err := c.Decode(frame)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Data) != 1 || resp.Data[0] != 0x2B {
		t.Errorf("data = %v, want [2B]", resp.Data)
	}
}

func TestExtraCRC16KnownVector(t *testing.T) {
	// Published CRC-16/ARC check value.
	if got := crc16([]byte("123456789")); got != 0x4B37 {
		t.Errorf("crc16(123456789) = 0x%04X, want 0x4B37", got)
	}
}

func TestExtraUnknownFunctionErrors(t *testing.T) {
	for _, variant := range []string{"tcp", "rtu"} {
		c, _ := NewCodec(variant)
		if _, err := c.Encode(&kernel.Request{Function: "bogus", Address: "0", Count: 1}); err == nil {
			t.Errorf("%s: expected error for unknown function", variant)
		}
	}
}

func TestExtraEncodeInvalidAddressErrors(t *testing.T) {
	c, _ := NewCodec("tcp")
	for _, addr := range []string{"", "abc", "0x10", "65536"} {
		if _, err := c.Encode(&kernel.Request{Function: "read_coils", Address: addr, Count: 1}); err == nil {
			t.Errorf("address %q: expected error", addr)
		}
	}
}

func TestExtraEncodeCountLimits(t *testing.T) {
	c, _ := NewCodec("tcp")
	if _, err := c.Encode(&kernel.Request{Function: "read_holding_registers", Address: "0", Count: 0}); err == nil {
		t.Error("expected error for 0 registers")
	}
	if _, err := c.Encode(&kernel.Request{Function: "read_holding_registers", Address: "0", Count: 126}); err == nil {
		t.Error("expected error for >125 registers")
	}
	if _, err := c.Encode(&kernel.Request{Function: "read_coils", Address: "0", Count: 2001}); err == nil {
		t.Error("expected error for >2000 coils")
	}
	if _, err := c.Encode(&kernel.Request{Function: "read_coils", Address: "0", Count: 2000}); err != nil {
		t.Errorf("2000 coils should be valid: %v", err)
	}
}

func TestExtraEncodeWriteMultipleValidation(t *testing.T) {
	c, _ := NewCodec("tcp")
	// Odd byte count.
	if _, err := c.Encode(&kernel.Request{Function: "write_multiple_registers", Address: "0", Data: []byte{1, 2, 3}}); err == nil {
		t.Error("expected error for odd data length")
	}
	// Byte count over 255 (and over the 246-byte PDU limit).
	big := make([]byte, 256)
	if _, err := c.Encode(&kernel.Request{Function: "write_multiple_registers", Address: "0", Data: big}); err == nil {
		t.Error("expected error for oversized write_multiple_registers data")
	}
	// Count mismatch.
	if _, err := c.Encode(&kernel.Request{Function: "write_multiple_registers", Address: "0", Count: 3, Data: []byte{1, 2}}); err == nil {
		t.Error("expected error for count mismatch")
	}
}

func TestExtraDecodeFunctionCodeMetadata(t *testing.T) {
	c, _ := NewCodec("tcp")
	frame := []byte{0x00, 0x01, 0x00, 0x00, 0x00, 0x07, 0x01, 0x03, 0x04, 0x00, 0x0A, 0x00, 0x14}
	resp, err := c.Decode(frame)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := resp.Metadata["function_code"].(int); !ok || got != 3 {
		t.Errorf("function_code = %v, want 3", resp.Metadata["function_code"])
	}
}

// mockTCPTransport feeds scripted responses to the Modbus TCP client. It
// deliberately splits responses into small chunks to exercise ReadFull.
type mockTCPTransport struct {
	mu        sync.Mutex
	respond   func(req []byte) [][]byte
	chunks    [][]byte
	cur       []byte
	closed    bool
	deadlines int
}

func (m *mockTCPTransport) Read(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for len(m.cur) == 0 {
		if len(m.chunks) == 0 {
			return 0, io.EOF
		}
		m.cur = m.chunks[0]
		m.chunks = m.chunks[1:]
	}
	n := copy(p, m.cur)
	m.cur = m.cur[n:]
	return n, nil
}

func (m *mockTCPTransport) Write(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.respond != nil {
		m.chunks = append(m.chunks, m.respond(append([]byte(nil), p...))...)
	}
	return len(p), nil
}

func (m *mockTCPTransport) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	return nil
}
func (m *mockTCPTransport) Addr() string { return "mock" }
func (m *mockTCPTransport) Alive() bool  { return true }
func (m *mockTCPTransport) SetDeadline(time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deadlines++
	return nil
}

func modbusResponse(req []byte, fc byte, data []byte) []byte {
	frame := make([]byte, 9+len(data))
	copy(frame[0:2], req[0:2]) // tx id
	binary.BigEndian.PutUint16(frame[4:6], uint16(3+len(data)))
	frame[6] = req[6]
	frame[7] = fc
	frame[8] = byte(len(data))
	copy(frame[9:], data)
	return frame
}

func chunked(b []byte, size int) [][]byte {
	var out [][]byte
	for len(b) > 0 {
		n := size
		if n > len(b) {
			n = len(b)
		}
		out = append(out, b[:n])
		b = b[n:]
	}
	return out
}

func TestExtraTCPClientFragmentedResponse(t *testing.T) {
	m := &mockTCPTransport{respond: func(req []byte) [][]byte {
		return chunked(modbusResponse(req, 3, []byte{0x00, 0x0A, 0x00, 0x14}), 1)
	}}
	c := newTCPClient(m, 1, &modbusCodec{variant: "tcp"})
	regs, err := c.ReadHoldingRegisters(0, 2)
	if err != nil {
		t.Fatalf("fragmented response failed: %v", err)
	}
	if len(regs) != 2 || regs[0] != 0x000A || regs[1] != 0x0014 {
		t.Errorf("regs = %v, want [10 20]", regs)
	}
}

func TestExtraTCPClientLargeResponse(t *testing.T) {
	data := make([]byte, 250)
	for i := 0; i < 125; i++ {
		binary.BigEndian.PutUint16(data[i*2:], uint16(1000+i))
	}
	m := &mockTCPTransport{respond: func(req []byte) [][]byte {
		return [][]byte{modbusResponse(req, 3, data)}
	}}
	c := newTCPClient(m, 1, &modbusCodec{variant: "tcp"})
	regs, err := c.ReadHoldingRegisters(0, 125)
	if err != nil {
		t.Fatalf("125-register response failed: %v", err)
	}
	if len(regs) != 125 || regs[0] != 1000 || regs[124] != 1124 {
		t.Errorf("unexpected regs: len=%d first=%v last=%v", len(regs), regs[0], regs[len(regs)-1])
	}
}

func TestExtraTCPClientTxIDMismatch(t *testing.T) {
	m := &mockTCPTransport{respond: func(req []byte) [][]byte {
		resp := modbusResponse(req, 3, []byte{0, 1})
		resp[0], resp[1] = resp[0]^0xFF, resp[1]^0xFF
		return [][]byte{resp}
	}}
	c := newTCPClient(m, 1, &modbusCodec{variant: "tcp"})
	if _, err := c.ReadHoldingRegisters(0, 1); err == nil {
		t.Fatal("expected transaction id mismatch error")
	}
}

func TestExtraTCPClientFunctionCodeMismatch(t *testing.T) {
	m := &mockTCPTransport{respond: func(req []byte) [][]byte {
		return [][]byte{modbusResponse(req, 4, []byte{0, 1})}
	}}
	c := newTCPClient(m, 1, &modbusCodec{variant: "tcp"})
	if _, err := c.ReadHoldingRegisters(0, 1); err == nil {
		t.Fatal("expected function code mismatch error")
	}
}

func TestExtraTCPClientShortResponseData(t *testing.T) {
	m := &mockTCPTransport{respond: func(req []byte) [][]byte {
		return [][]byte{modbusResponse(req, 3, []byte{0x00, 0x0A})}
	}}
	c := newTCPClient(m, 1, &modbusCodec{variant: "tcp"})
	if _, err := c.ReadHoldingRegisters(0, 2); err == nil {
		t.Fatal("expected error for short register response")
	}
}

func TestExtraTCPClientConcurrent(t *testing.T) {
	m := &mockTCPTransport{respond: func(req []byte) [][]byte {
		addr := binary.BigEndian.Uint16(req[8:10])
		val := make([]byte, 2)
		binary.BigEndian.PutUint16(val, addr+0x100)
		return chunked(modbusResponse(req, 3, val), 3)
	}}
	c := newTCPClient(m, 1, &modbusCodec{variant: "tcp"})
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(addr uint16) {
			defer wg.Done()
			regs, err := c.ReadHoldingRegisters(addr, 1)
			if err != nil {
				errs <- err
				return
			}
			if len(regs) != 1 || regs[0] != addr+0x100 {
				errs <- fmt.Errorf("addr %d got %v", addr, regs)
			}
		}(uint16(i))
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestExtraTCPClientDoesNotMutateMetadata(t *testing.T) {
	m := &mockTCPTransport{respond: func(req []byte) [][]byte {
		return [][]byte{modbusResponse(req, 3, []byte{0, 1})}
	}}
	c := newTCPClient(m, 7, &modbusCodec{variant: "tcp"})
	md := map[string]any{"foo": "bar"}
	_, err := c.handle(context.Background(), &kernel.Request{
		Function: "read_holding_registers", Address: "0", Count: 1, Metadata: md,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := md["unit_id"]; ok {
		t.Error("caller metadata was mutated with unit_id")
	}
}
