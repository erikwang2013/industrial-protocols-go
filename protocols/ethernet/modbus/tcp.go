// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package modbus

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
	"github.com/erikwang2013/industrial-protocols-go/kernel/pipeline"
	"github.com/erikwang2013/industrial-protocols-go/kernel/transport"
)

// TCPClient is a high-level Modbus TCP client with optional middleware.
type TCPClient struct {
	handle pipeline.Handler
	tr     transport.Transport
	mu     sync.Mutex
}

// NewTCPClient dials a Modbus TCP server and returns a client with the given unit ID.
func NewTCPClient(address string, unitID byte) (*TCPClient, error) {
	tr, err := transport.DialTCP(address)
	if err != nil {
		return nil, err
	}
	codec, err := NewCodec("tcp")
	if err != nil {
		tr.Close()
		return nil, err
	}
	return newTCPClient(tr, unitID, codec), nil
}

func newTCPClient(tr transport.Transport, unitID byte, codec *modbusCodec) *TCPClient {
	c := &TCPClient{tr: tr}
	c.handle = func(ctx context.Context, req *kernel.Request) (*kernel.Response, error) {
		c.mu.Lock()
		defer c.mu.Unlock()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// Shallow-copy the request and its metadata so concurrent callers never
		// share (or mutate) the same map.
		r := *req
		md := make(map[string]any, len(req.Metadata)+1)
		for k, v := range req.Metadata {
			md[k] = v
		}
		md["unit_id"] = unitID
		r.Metadata = md

		raw, err := codec.Encode(&r)
		if err != nil {
			return nil, err
		}
		if err := setDeadline(ctx, tr); err != nil {
			return nil, err
		}
		if _, err := tr.Write(raw); err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		// MBAP: txID(2) + protocolID(2) + length(2) + unitID(1), then unitID+PDU.
		hdr := make([]byte, 7)
		if _, err := io.ReadFull(tr, hdr); err != nil {
			return nil, err
		}
		if pid := binary.BigEndian.Uint16(hdr[2:4]); pid != 0 {
			return nil, fmt.Errorf("modbus: unexpected protocol id %d", pid)
		}
		length := int(binary.BigEndian.Uint16(hdr[4:6]))
		if length < 2 || length > 254 {
			return nil, fmt.Errorf("modbus: invalid MBAP length %d", length)
		}
		// hdr already contains the unit ID, which the MBAP length includes.
		body := make([]byte, length-1)
		if _, err := io.ReadFull(tr, body); err != nil {
			return nil, err
		}
		frame := append(hdr, body...)

		wantTx := binary.BigEndian.Uint16(raw[0:2])
		if gotTx := binary.BigEndian.Uint16(hdr[0:2]); gotTx != wantTx {
			return nil, fmt.Errorf("modbus: transaction id mismatch (got %d, want %d)", gotTx, wantTx)
		}

		resp, err := codec.Decode(frame)
		if err != nil {
			return nil, err
		}
		if resp.Metadata != nil {
			if fc, ok := resp.Metadata["function_code"].(int); ok && fc != int(raw[7]) {
				return nil, fmt.Errorf("modbus: response function code %d does not match request %d", fc, raw[7])
			}
		}
		return resp, nil
	}
	return c
}

// setDeadline clears any previous deadline and applies the context deadline.
func setDeadline(ctx context.Context, tr transport.Transport) error {
	// Clear first: a previous request's deadline must not leak into this one.
	if err := transport.SetDeadline(tr, time.Time{}); err != nil {
		return err
	}
	return transport.DeadlineFromContext(ctx, tr)
}

// WithTimeout wraps the handler with a timeout middleware.
func (c *TCPClient) WithTimeout(d time.Duration) *TCPClient {
	c.handle = pipeline.Chain(pipeline.Timeout(d))(c.handle)
	return c
}

// WithRetry wraps the handler with a retry middleware. Only read requests are
// retried: re-sending writes can duplicate non-idempotent operations.
func (c *TCPClient) WithRetry(max int, backoff pipeline.BackoffFunc) *TCPClient {
	next := c.handle
	retrying := pipeline.Retry(max, backoff)(next)
	c.handle = func(ctx context.Context, req *kernel.Request) (*kernel.Response, error) {
		if isReadFunction(req.Function) {
			return retrying(ctx, req)
		}
		return next(ctx, req)
	}
	return c
}

func isReadFunction(fn string) bool {
	switch fn {
	case "read_coils", "read_discrete_inputs", "read_holding_registers", "read_input_registers":
		return true
	}
	return false
}

// Close shuts down the underlying transport.
func (c *TCPClient) Close() error {
	return c.tr.Close()
}

// ReadCoils reads coil status from the device.
func (c *TCPClient) ReadCoils(address uint16, count uint16) ([]bool, error) {
	req := &kernel.Request{Function: "read_coils", Address: fmt.Sprintf("%d", address), Count: int(count)}
	resp, err := c.handle(context.Background(), req)
	if err != nil {
		return nil, err
	}
	need := (int(count) + 7) / 8
	if len(resp.Data) < need {
		return nil, fmt.Errorf("modbus: coil response has %d bytes, need %d", len(resp.Data), need)
	}
	bits := make([]bool, count)
	for i := 0; i < int(count); i++ {
		bits[i] = resp.Data[i/8]&(1<<uint(i%8)) != 0
	}
	return bits, nil
}

// ReadHoldingRegisters reads holding registers from the device.
func (c *TCPClient) ReadHoldingRegisters(address uint16, count uint16) ([]uint16, error) {
	req := &kernel.Request{Function: "read_holding_registers", Address: fmt.Sprintf("%d", address), Count: int(count)}
	resp, err := c.handle(context.Background(), req)
	if err != nil {
		return nil, err
	}
	if len(resp.Data) < int(count)*2 {
		return nil, fmt.Errorf("modbus: register response has %d bytes, need %d", len(resp.Data), int(count)*2)
	}
	regs := make([]uint16, count)
	for i := 0; i < int(count); i++ {
		regs[i] = binary.BigEndian.Uint16(resp.Data[i*2 : i*2+2])
	}
	return regs, nil
}
