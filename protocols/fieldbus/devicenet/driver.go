// Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz

package devicenet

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

// NewSocketCANDriver creates a DeviceNet codec paired with a SocketCAN bridge
// for the given network interface (e.g. "can0", "vcan0").
func NewSocketCANDriver(iface string, macID byte) (bridge.Bridge, kernel.Codec, error) {
	return bridge.NewCANBridge(iface), &dnCodec{macID: macID}, nil
}

// NewGatewayDriver creates a DeviceNet gateway codec paired with a TCP GatewayBridge.
func NewGatewayDriver(address string) (bridge.Bridge, kernel.Codec, error) {
	return bridge.NewGatewayBridge(address), &dnGatewayCodec{}, nil
}

// ReadyHandler returns a pipeline.Handler that starts the given bridge driver
// and provides a simple request/response loop with a 5-second timeout. The
// returned close function stops the bridge and is safe to call more than once.
func ReadyHandler(driver func() (bridge.Bridge, kernel.Codec, error)) (pipeline.Handler, func() error, error) {
	if driver == nil {
		return nil, nil, fmt.Errorf("devicenet: nil bridge driver")
	}
	b, codec, err := driver()
	if err != nil {
		return nil, nil, err
	}
	if b == nil || codec == nil {
		return nil, nil, fmt.Errorf("devicenet: bridge driver returned nil")
	}
	if err := b.Start(); err != nil {
		return nil, nil, err
	}
	tr := b.Transport()
	if tr == nil {
		_ = b.Stop()
		return nil, nil, fmt.Errorf("devicenet: bridge has no transport")
	}
	h := pipeline.Chain(
		pipeline.Timeout(5 * time.Second),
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
		buf := make([]byte, 64)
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
