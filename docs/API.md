# API 参考 — Industrial Protocols Go

> 项目概览见 [README](../README.md) · 英文版：[API.en.md](API.en.md)

---

## 核心接口

```go
// kernel/protocol.go — 每个协议模块必须实现
type Protocol interface {
    Name()        string              // "modbus"
    Variants()    []string            // ["tcp", "rtu"]
    DefaultPort() int                 // 502
    NewCodec(variant string) (Codec, error)
}

// kernel/codec.go — 编解码
type Codec interface {
    Encode(req *Request) ([]byte, error)
    Decode(data []byte) (*Response, error)
}

// kernel/transport/transport.go — 传输信道
type Transport interface {
    io.ReadWriter
    io.Closer
    Addr()  string
    Alive() bool
}

// kernel/pipeline/pipeline.go — 中间件
type Handler    func(ctx context.Context, req *Request) (*Response, error)
type Middleware func(next Handler) Handler
```

## 中间件链

```
Request → [Timeout] → [Retry] → [CircuitBreaker] → [Logger] → Codec.Encode → Transport.Write
Response ← Codec.Decode ← Transport.Read
```

内置中间件：

| 中间件 | 构造 | 说明 |
|--------|------|------|
| `Timeout` | `Timeout(d time.Duration)` | 仅设置 context 截止时间；阻塞的 Transport 读写不会自动响应 context，需在 handler 中调用 `transport.DeadlineFromContext(ctx, tr)`（或 `transport.SetDeadline`）把截止时间同步到底层连接（仅对实现 `DeadlineSetter` 的传输生效；ctx 无截止时间时为空操作） |
| `Retry` | `Retry(max int, backoff BackoffFunc)` | `max` 为总尝试次数（含首次）；linear / exponential / jitter 三种退避；`JitterBackoff` 使用真随机，等待时间为 `[d/2, 3d/2)`，其中 `d = base * attempt`；context 取消/超时和参数类错误不重试 |
| `CircuitBreaker` | `NewCircuitBreaker(threshold int, cooldown time.Duration)` | closed → open → half-open 三态熔断；冷却后进入半开状态且同一时刻只放行一个探测请求，探测成功则关闭，失败则重新打开；context 取消/超时不记为失败 |
| `Logger` | `Logger(logger *log.Logger)` | 结构化请求日志 |

## 指标（Metrics）

`kernel/metrics` 目前只提供 `Recorder` 接口和 `NoopRecorder()` 空实现，**不包含 Prometheus 或其他指标后端实现**。需要采集指标时，请自行实现 `Recorder` 并接入所选后端：

```go
type Recorder interface {
    Inc(name string, labels map[string]string)
    Observe(name string, value float64, labels map[string]string)
}
```

## TLS 安全传输

`kernel/security` 只包装 `Transport`，不修改协议编解码；最低 TLS 版本为 1.2，握手超时为 10 秒，并通过 `SetDeadline` 传递截止时间。

- `security.TLSConfig(certFile, keyFile, caFile, serverName...) (*tls.Config, error)`：加载证书/私钥；`caFile` 为空时使用系统根证书，非空时加载为 `RootCAs`；可选参数 `serverName` 设置 `tls.Config.ServerName`。
- `security.NewSecureTransport(inner, cfg) (transport.Transport, error)`：用 `tls.Client` 包装已有 `Transport`。若 `cfg.ServerName` 为空且未设置 `InsecureSkipVerify`，则从 `inner.Addr()` 的主机名推导 `ServerName`（仍为空时返回错误）。
- `security.TLSConfigServer(certFile, keyFile, caFile) (*tls.Config, error)`：创建服务端 TLS 配置；`caFile` 非空时设置 `ClientAuth: tls.RequireAndVerifyClientCert`，要求并校验客户端证书（由调用方使用 `tls.Server` 等完成服务端握手）。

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

`transport.SetDeadline(tr, t)` 直接设置绝对截止时间；`transport.DeadlineFromContext(ctx, tr)` 在 context 带有截止时间时调用它，无截止时间或传输未实现 `DeadlineSetter` 时为空操作。TCP/UDP/Pipe/Serial、连接池包装与 TLS 包装均支持截止时间传递。

## 使用指南

### 安装

Kernel 核心库是必需的依赖，协议模块按需引入。kernel 与 40 个协议模块按同一版本号同步发布（当前为 `v1.1.6`，对应 tag 为 `kernel/v1.1.6` 与 `protocols/<path>/v1.1.6`）；仓库内示例 `examples/modbus_basic` 不单独发布版本，随仓库通过 `go.work` / `replace` 使用。发布脚本 `scripts/release.sh` 在打 tag 前会校验所有 `go.mod` 的内部依赖版本与目标版本一致。

```bash
# 核心库（必须）
go get github.com/erikwang2013/industrial-protocols-go/kernel@v1.1.6
```

**工业以太网（5）：**

```bash
go get github.com/erikwang2013/industrial-protocols-go/protocols/ethernet/modbus@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/ethernet/bacnet@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/ethernet/ethernetip@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/ethernet/opcua@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/ethernet/profinet@v1.1.6
```

**现场总线（11）：**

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

**IoT / 消息（2）：**

```bash
go get github.com/erikwang2013/industrial-protocols-go/protocols/iot/mqtt@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/iot/hartip@v1.1.6
```

**汽车总线（5）：**

```bash
go get github.com/erikwang2013/industrial-protocols-go/protocols/automotive/lin@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/automotive/kline@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/automotive/flexray@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/automotive/saej1850@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/automotive/most@v1.1.6
```

**楼宇 / 照明（2）：**

```bash
go get github.com/erikwang2013/industrial-protocols-go/protocols/building/dali@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/building/lonworks@v1.1.6
```

**硬件桥接（12）：**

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

> `protocols/bridge/safej1850` 已提供可用编解码实现（变体 `serial`）：serial 变体输出自定义 16 字节 can_frame 兼容格式，非标准 J1850 串口字节流。

**系统总线（3）：**

```bash
go get github.com/erikwang2013/industrial-protocols-go/protocols/system/pci@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/system/vme@v1.1.6
go get github.com/erikwang2013/industrial-protocols-go/protocols/system/cpci@v1.1.6
```

> **pkg.go.dev 地址：** `https://pkg.go.dev/github.com/erikwang2013/industrial-protocols-go/` + 子模块路径（如 `/kernel`、`/protocols/ethernet/modbus`）

### Modbus TCP 读写

`Request.Address` 使用十进制字符串表示原始 Modbus PDU 地址（`uint16`，范围 0-65535），**不做 4xxxx/3xxxx 保持寄存器/输入寄存器编号换算**；例如读取保持寄存器 0 应使用 `Address: "0"`，而不是 `"40001"`。

`pipeline.Timeout` 只设置 context 截止时间；由于 `Transport` 的 Read/Write 不接收 context，handler 中调用 `transport.DeadlineFromContext(ctx, tr)` 将截止时间同步到底层连接（实现 `DeadlineSetter` 的传输才会生效）。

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

### 使用 ConnectionManager + 连接池

```go
mgr := connection.NewManager(&connection.PooledStrategy{DefaultPoolSize: 5})
defer mgr.Shutdown()

// 注册设备（从代码）；Pool 可按设备覆盖 DefaultPoolSize 并设置 IdleTimeout
if err := mgr.Register(&connection.DeviceConfig{
    Name: "plc-001", Network: "tcp", Addr: "192.168.1.10:502",
    Timeout: 3 * time.Second,
    Pool:    &connection.PoolConfig{MaxSize: 5, IdleTimeout: 30 * time.Second},
}); err != nil {
    log.Fatal(err)
}

// 或从 YAML 配置加载
repo, err := config.Load("devices.yaml")
if err != nil {
    log.Fatal(err)
}
for _, cfg := range repo.All() {
    if err := mgr.Register(cfg); err != nil {
        log.Fatal(err)
    }
}

// 获取连接 → 使用 → 归还
tr, err := mgr.Acquire("plc-001")
if err != nil {
    log.Fatal(err)
}
defer mgr.Release(tr)
// ... 协议读写 ...

// 健康检查（内部会 Acquire/Release，不会泄漏连接）
status := mgr.Health("plc-001")
```

### MQTT 发布订阅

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

// 发送 CONNECT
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

// 发布消息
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

// 订阅主题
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

### 使用 Vendor 预设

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

### 协议间网关转换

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

> **注意（以 MQTT 作为目标协议）：** `GatewayEngine.Transform` 对源和目标传输都执行同步的 `Encode → Write → Read → Decode` 往返，且不会自动发送 MQTT CONNECT 握手。MQTT `publish` 在 QoS 0 下没有响应帧，因此把 MQTT 作为 `Dst` 时会阻塞到 deadline 并返回读取错误；当前网关只适用于目标协议具有请求-响应语义的场景。需要发布到 MQTT 时，请在网关之外单独管理 MQTT 会话与发布。

### ReadyHandler 快捷入口

部分网关/串口/CAN 协议模块提供 `ReadyHandler`，返回 `(pipeline.Handler, func() error, error)`；第二个返回值是停止底层 Bridge 的关闭函数（可安全重复调用），成功创建后应 `defer closeFn()`：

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

不同驱动的参数可能不同（例如 CAN 驱动接收接口名或 `(iface, nodeID)`，`devicenet.ReadyHandler` 接收驱动工厂函数），具体示例见各模块 README。

### 自定义协议

实现一个新协议只需两个文件：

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
