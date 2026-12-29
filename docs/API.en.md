# API Reference — Industrial Protocols Go

> Project overview: [README](../README.en.md) · 中文版：[API.md](API.md)

---

## Core Interfaces

```go
// kernel/protocol.go — every protocol module must implement
type Protocol interface {
    Name()        string              // "modbus"
    Variants()    []string            // ["tcp", "rtu"]
    DefaultPort() int                 // 502
    NewCodec(variant string) (Codec, error)
}

// kernel/codec.go — encode/decode
type Codec interface {
    Encode(req *Request) ([]byte, error)
    Decode(data []byte) (*Response, error)
}

// kernel/transport/transport.go — transport channel
type Transport interface {
    io.ReadWriter
    io.Closer
    Addr()  string
    Alive() bool
}

// kernel/pipeline/pipeline.go — middleware
type Handler    func(ctx context.Context, req *Request) (*Response, error)
type Middleware func(next Handler) Handler
```

## Middleware Chain

```
Request → [Timeout] → [Retry] → [CircuitBreaker] → [Logger] → Codec.Encode → Transport.Write
Response ← Codec.Decode ← Transport.Read
```

Built-in middleware:

| Middleware | Constructor | Description |
|--------|------|------|
| `Timeout` | `Timeout(d time.Duration)` | Sets a context deadline only; blocking Transport reads/writes do not observe context automatically, so call `transport.DeadlineFromContext(ctx, tr)` (or `transport.SetDeadline`) inside the handler to propagate the deadline to the underlying connection (effective only for transports implementing `DeadlineSetter`; a no-op when the context has no deadline) |
| `Retry` | `Retry(max int, backoff BackoffFunc)` | `max` is the total number of attempts (including the first); linear / exponential / jitter backoff strategies; `JitterBackoff` uses true randomness and waits a duration in `[d/2, 3d/2)` where `d = base * attempt`; context cancellation/deadline and argument errors are not retried |
| `CircuitBreaker` | `NewCircuitBreaker(threshold int, cooldown time.Duration)` | closed → open → half-open three-state breaker; after cooldown only one probe request is allowed at a time, closing the breaker on success and re-opening it on failure; context cancellation/deadline is not counted as a failure |
| `Logger` | `Logger(logger *log.Logger)` | Structured request logging |

## Metrics

`kernel/metrics` currently provides only the `Recorder` interface and a `NoopRecorder()` no-op implementation — **there is no Prometheus or other metrics backend implementation built in**. Implement `Recorder` yourself and wire it to your chosen backend:

```go
type Recorder interface {
    Inc(name string, labels map[string]string)
    Observe(name string, value float64, labels map[string]string)
}
```

## TLS Transport Security

`kernel/security` only wraps `Transport` without changing protocol codecs; the minimum TLS version is 1.2, the handshake timeout is 10 seconds, and deadlines propagate through `SetDeadline`.

- `security.TLSConfig(certFile, keyFile, caFile, serverName...) (*tls.Config, error)`: loads the certificate/key; `caFile` empty uses system roots, while a non-empty path is loaded into `RootCAs`; the optional `serverName` sets `tls.Config.ServerName`.
- `security.NewSecureTransport(inner, cfg) (transport.Transport, error)`: wraps an existing `Transport` with `tls.Client`. If `cfg.ServerName` is empty and `InsecureSkipVerify` is not set, it derives `ServerName` from the host in `inner.Addr()` (returning an error if still empty).
- `security.TLSConfigServer(certFile, keyFile, caFile) (*tls.Config, error)`: creates a server-side TLS config; when `caFile` is non-empty it sets `ClientAuth: tls.RequireAndVerifyClientCert` to require and verify client certificates (the caller completes the server handshake with `tls.Server` or equivalent).

```go
cfg, err := security.TLSConfig("client.crt", "client.key", "ca.crt", "plc.example")
if err != nil {
    log.Fatal(err)
}
inner, err := transport.DialTCP("192.168.1.10:502")
if err != nil {
    log.Fatal(err)
}
tr, err := security.NewSecureTransport(inner, cfg)
if err != nil {
    inner.Close()
    log.Fatal(err)
}
defer tr.Close()
```

`transport.SetDeadline(tr, t)` sets an absolute deadline directly; `transport.DeadlineFromContext(ctx, tr)` applies the context deadline when present and is a no-op when the context has no deadline or the transport does not implement `DeadlineSetter`. TCP/UDP/Pipe/Serial, connection-pool wrappers, and the TLS wrapper all support deadline propagation.

## Usage Guide

### Installation

The kernel library is required. Protocol modules are imported on demand. The kernel and 40 protocol modules are released in lockstep under the same version number (currently `v1.1.6`, tagged as `kernel/v1.1.6` and `protocols/<path>/v1.1.6`); the in-repo example `examples/modbus_basic` is not published separately and is used via `go.work` / `replace`. Before creating tags, `scripts/release.sh` validates that every internal `require` in all `go.mod` files matches the target version.

```bash
# Kernel (required)
go get github.com/erikwang2013/industrial-protocols-go/kernel@v1.1.6
```

**Industrial Ethernet (5):**

```bash
go get github.com/erikwang2013/industrial-protocols-go/protocols/ethernet/modbus@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/ethernet/bacnet@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/ethernet/ethernetip@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/ethernet/opcua@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/ethernet/profinet@v1.1.6
```

**Fieldbus (11):**

```bash
go get github.com/erikwang2013/industrial-protocols-go/protocols/fieldbus/hart@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/fieldbus/cclink@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/fieldbus/dnp3@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/fieldbus/iec61850@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/fieldbus/profibus@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/fieldbus/canopen@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/fieldbus/devicenet@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/fieldbus/foundationfieldbus@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/fieldbus/asinterface@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/fieldbus/iolink@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/fieldbus/cclinkie@v1.1.6
```

**IoT / Messaging (2):**

```bash
go get github.com/erikwang2013/industrial-protocols-go/protocols/iot/mqtt@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/iot/hartip@v1.1.6
```

**Automotive (5):**

```bash
go get github.com/erikwang2013/industrial-protocols-go/protocols/automotive/lin@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/automotive/kline@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/automotive/flexray@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/automotive/saej1850@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/automotive/most@v1.1.6
```

**Building / Lighting (2):**

```bash
go get github.com/erikwang2013/industrial-protocols-go/protocols/building/dali@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/building/lonworks@v1.1.6
```

**Hardware Bridges (12):**

```bash
go get github.com/erikwang2013/industrial-protocols-go/protocols/bridge/ethercat@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/bridge/powerlink@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/bridge/sercos@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/bridge/sercos1@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/bridge/controlnet@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/bridge/interbus@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/bridge/worldfip@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/bridge/lightbus@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/bridge/modbusplus@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/bridge/isa100@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/bridge/wirelesshart@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/bridge/safej1850@v1.1.6
```

> `protocols/bridge/safej1850` now provides a usable codec (`serial` variant): the serial variant outputs a custom 16-byte can_frame-compatible format, not a standard J1850 serial byte stream.

**System Bus (3):**

```bash
go get github.com/erikwang2013/industrial-protocols-go/protocols/system/pci@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/system/vme@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/system/cpci@v1.1.6
```

> **pkg.go.dev URL:** `https://pkg.go.dev/github.com/erikwang2013/industrial-protocols-go/` + submodule path (e.g. `/kernel`, `/protocols/ethernet/modbus`)

### Modbus TCP Read/Write

`Request.Address` is a decimal string containing the raw Modbus PDU address (`uint16`, range 0-65535); **no 4xxxx/3xxxx holding/input register reference conversion is performed**. For example, holding register 0 is addressed as `Address: "0"`, not `"40001"`.

`pipeline.Timeout` only sets a context deadline; because `Transport` Read/Write does not accept a context, the handler calls `transport.DeadlineFromContext(ctx, tr)` to propagate the deadline to the underlying connection (effective for transports implementing `DeadlineSetter`).

```go
package main

import (
    "context"
    "log"
    "time"

    "github.com/erikwang2013/industrial-protocols-go/kernel"
    "github.com/erikwang2013/industrial-protocols-go/kernel/pipeline"
    "github.com/erikwang2013/industrial-protocols-go/kernel/transport"
    "github.com/erikwang2013/industrial-protocols-go/protocols/ethernet/modbus"
)

func main() {
    tr, err := transport.DialTCP("192.168.1.10:502")
    if err != nil {
        log.Fatal(err)
    }
    defer tr.Close()

    codec, err := modbus.NewCodec("tcp")
    if err != nil {
        log.Fatal(err)
    }
    handler := func(ctx context.Context, req *kernel.Request) (*kernel.Response, error) {
        if req.Metadata == nil {
            req.Metadata = map[string]any{}
        }
        req.Metadata["unit_id"] = byte(1)
        if err := transport.DeadlineFromContext(ctx, tr); err != nil {
            return nil, err
        }
        raw, err := codec.Encode(req)
        if err != nil {
            return nil, err
        }
        if _, err := tr.Write(raw); err != nil {
            return nil, err
        }
        buf := make([]byte, 512)
        n, err := tr.Read(buf)
        if err != nil {
            return nil, err
        }
        return codec.Decode(buf[:n])
    }

    wrapped := pipeline.Chain(
        pipeline.Timeout(3*time.Second),
        pipeline.Retry(3, pipeline.ExponentialBackoff(100*time.Millisecond)),
    )(handler)

    resp, err := wrapped(context.Background(), &kernel.Request{
        Function: "read_holding_registers",
        Address:  "0",
        Count:    2,
    })
    if err != nil {
        log.Fatal(err)
    }
    log.Printf("Registers: %x", resp.Data)
}
```

### Using ConnectionManager + Connection Pool

```go
mgr := connection.NewManager(&connection.PooledStrategy{DefaultPoolSize: 5})
defer mgr.Shutdown()

// Register device (from code); Pool can override DefaultPoolSize per device and set IdleTimeout
if err := mgr.Register(&connection.DeviceConfig{
    Name: "plc-001", Network: "tcp", Addr: "192.168.1.10:502",
    Timeout: 3 * time.Second,
    Pool:    &connection.PoolConfig{MaxSize: 5, IdleTimeout: 30 * time.Second},
}); err != nil {
    log.Fatal(err)
}

// Or load from YAML config
repo, err := config.Load("devices.yaml")
if err != nil {
    log.Fatal(err)
}
for _, cfg := range repo.All() {
    if err := mgr.Register(cfg); err != nil {
        log.Fatal(err)
    }
}

// Acquire connection → use → release
tr, err := mgr.Acquire("plc-001")
if err != nil {
    log.Fatal(err)
}
defer mgr.Release(tr)
// ... protocol read/write ...

// Health check (internally Acquire/Release; does not leak connections)
status := mgr.Health("plc-001")
```

### MQTT Publish/Subscribe

```go
tr, err := transport.DialTCP("broker.emqx.io:1883")
if err != nil {
    log.Fatal(err)
}
defer tr.Close()

codec, err := mqtt.New().NewCodec("tcp")
if err != nil {
    log.Fatal(err)
}

// Send CONNECT
connect, err := codec.Encode(&kernel.Request{
    Function: "connect",
    Metadata: map[string]any{"client_id": "goclient"},
})
if err != nil {
    log.Fatal(err)
}
if _, err := tr.Write(connect); err != nil {
    log.Fatal(err)
}
buf := make([]byte, 256)
n, err := tr.Read(buf)
if err != nil {
    log.Fatal(err)
}
if _, err := codec.Decode(buf[:n]); err != nil { // CONNACK
    log.Fatal(err)
}

// Publish message
pub, err := codec.Encode(&kernel.Request{
    Function: "publish",
    Address:  "sensor/temperature",
    Data:     []byte("25.5"),
})
if err != nil {
    log.Fatal(err)
}
if _, err := tr.Write(pub); err != nil {
    log.Fatal(err)
}

// Subscribe to topic
sub, err := codec.Encode(&kernel.Request{
    Function: "subscribe",
    Address:  "sensor/#",
})
if err != nil {
    log.Fatal(err)
}
if _, err := tr.Write(sub); err != nil {
    log.Fatal(err)
}
```

### Using Vendor Presets

```go
reg := vendor.NewRegistry()
vendor.RegisterSiemens(reg)
vendor.RegisterRockwell(reg)

profile, ok := reg.Find("Siemens", "S7-1200")
if !ok {
    log.Fatal("vendor profile not found")
}
// profile.Defaults["protocol"] = "modbus"
// profile.Defaults["port"]     = 502
// profile.Defaults["endian"]   = "big"
```

### Cross-Protocol Gateway Transformation

```go
engine := gateway.New()
engine.Add(gateway.Rule{
    Src: modbus.NewProtocol(),
    Dst: mqtt.New(),
    Map: func(srcResp *kernel.Response) *kernel.Request {
        return &kernel.Request{
            Function: "publish",
            Address:  "plc/registers",
            Data:     srcResp.Data,
        }
    },
})

ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()

srcTr, err := transport.DialTCP("192.168.1.10:502")
if err != nil {
    log.Fatal(err)
}
defer srcTr.Close()
dstTr, err := transport.DialTCP("broker.emqx.io:1883")
if err != nil {
    log.Fatal(err)
}
defer dstTr.Close()

resp, err := engine.Transform(ctx, srcTr, dstTr, &kernel.Request{
    Function: "read_holding_registers", Address: "0", Count: 2,
})
if err != nil {
    log.Fatal(err)
}
log.Printf("Mapped response: %x", resp.Data)
```

> **Caveat (MQTT as the destination protocol):** `GatewayEngine.Transform` performs a synchronous `Encode → Write → Read → Decode` round trip on both the source and destination transports, and it does not send an MQTT CONNECT handshake automatically. An MQTT `publish` at QoS 0 produces no response frame, so using MQTT as `Dst` will block until the deadline and return a read error; the gateway is currently suitable only when the destination protocol has request-response semantics. To publish to MQTT, manage the MQTT session and publishing separately outside the gateway.

### ReadyHandler Helper

Some gateway/serial/CAN protocol modules provide `ReadyHandler`, which returns `(pipeline.Handler, func() error, error)`; the second return value stops the underlying Bridge and is safe to call more than once. After a successful call, `defer closeFn()`:

```go
handler, closeFn, err := profibus.ReadyHandler("192.168.0.50:2000")
if err != nil {
    log.Fatal(err)
}
defer closeFn()

_, err = handler(context.Background(), &kernel.Request{Function: "read", Address: "0"})
if err != nil {
    log.Fatal(err)
}
```

Signatures vary by driver (for example, CAN drivers take an interface name or `(iface, nodeID)`, and `devicenet.ReadyHandler` takes a driver factory); see each module README for examples.

### Custom Protocol

Implementing a new protocol requires only two files:

```go
// myproto/myproto.go
type MyProtocol struct{}

func (p *MyProtocol) Name() string              { return "myproto" }
func (p *MyProtocol) Variants() []string        { return []string{"tcp"} }
func (p *MyProtocol) DefaultPort() int          { return 9000 }
func (p *MyProtocol) NewCodec(v string) (kernel.Codec, error) {
    return &myCodec{}, nil
}

type myCodec struct{}

func (c *myCodec) Encode(req *kernel.Request) ([]byte, error) {
    return []byte(req.Function + ":" + req.Address), nil
}

func (c *myCodec) Decode(data []byte) (*kernel.Response, error) {
    return &kernel.Response{Data: data}, nil
}
```

---

MIT — Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz
