// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package modbusplus

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/erikwang2013/industrial-protocols-go/kernel"
	"github.com/erikwang2013/industrial-protocols-go/kernel/bridge"
	"github.com/erikwang2013/industrial-protocols-go/kernel/pipeline"
	"github.com/erikwang2013/industrial-protocols-go/kernel/transport"
)

// NewGatewayDriver creates a Modbus Plus GatewayBridge + codec for the given
// TCP address (e.g. "192.168.1.100:2010").
func NewGatewayDriver(address string) (bridge.Bridge, kernel.Codec, error) {
	return bridge.NewGatewayBridge(address), &modbusplusCodec{}, nil
}

// NewCmdDriver creates a Modbus Plus codec paired with a CmdBridge
// wrapping the sa85_cli command-line utility.
func NewCmdDriver(toolPath string) (bridge.Bridge, kernel.Codec, error) {
	b := bridge.NewCmdBridge(toolPath, "--node", "1", "--read")
	return b, &modbusplusCodec{}, nil
}

// ReadyHandler returns a pipeline.Handler that starts the bridge and provides
// a request/response loop with a 5-second timeout and 3 retries. The returned
// close function stops the bridge and is safe to call more than once.
func ReadyHandler(address string) (pipeline.Handler, func() error, error) {
	b := bridge.NewGatewayBridge(address)
	codec := &modbusplusCodec{}
	if err := b.Start(); err != nil {
		return nil, nil, err
	}
	tr := b.Transport()
	if tr == nil {
		_ = b.Stop()
		return nil, nil, fmt.Errorf("modbusplus: gateway bridge has no transport")
	}
	h := pipeline.Chain(
		pipeline.Timeout(5*time.Second),
		pipeline.Retry(3, pipeline.LinearBackoff(100*time.Millisecond)),
	)(func(ctx context.Context, req *kernel.Request) (*kernel.Response, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		raw, err := codec.Encode(req)
		if err != nil {
			return nil, err
		}
		// Clear any previous deadline, then apply this context's deadline.
		if err := transport.SetDeadline(tr, time.Time{}); err != nil {
			return nil, err
		}
		if err := transport.DeadlineFromContext(ctx, tr); err != nil {
			return nil, err
		}
		if _, err := tr.Write(raw); err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		buf := make([]byte, 4096)
		n, err := tr.Read(buf)
		if err != nil {
			return nil, err
		}
		return codec.Decode(buf[:n])
	})
	var once sync.Once
	var closeErr error
	closeFn := func() error {
		once.Do(func() { closeErr = b.Stop() })
		return closeErr
	}
	return h, closeFn, nil
}
