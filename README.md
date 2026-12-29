[English](README.en.md) | 中文 | [한국어](docs/translations/ko/README.md) | [Русский](docs/translations/ru/README.md) | [Deutsch](docs/translations/de/README.md) | [Français](docs/translations/fr/README.md) | [Español](docs/translations/es/README.md) | [Português](docs/translations/pt/README.md) | [हिन्दी](docs/translations/hi/README.md) | [العربية](docs/translations/ar/README.md) | [বাংলা](docs/translations/bn/README.md) | [Bahasa Indonesia](docs/translations/id/README.md) | [日本語](docs/translations/ja/README.md)

# Industrial Protocols Go

Go 语言工业网络通信协议集 —— 分层 + 中间件架构，包含 40 个协议模块。各协议实现深度不同：19 个按协议字段编解码（覆盖下表功能子集，不代表完整协议一致性）、5 个自定义网关二进制帧、13 个文本/CLI 透传、3 个原始读写透传，详见下方协议支持状态。

> 参考 PHP 实现: [github.com/erikwang2013/industrial-protocols](https://github.com/erikwang2013/industrial-protocols)

---

## 项目设计

### 架构分层

```
┌──────────────────────────────────────────────────┐
│                User Application                   │
├──────────────────────────────────────────────────┤
│  Pipeline Middleware                               │
│  Retry · Timeout · CircuitBreaker · Logger        │
├──────────────────────────────────────────────────┤
│  Kernel                                           │
│  ConnectionManager · ConfigRepository              │
│  GatewayEngine · Bridge · Vendor · Event          │
│  Metrics (noop only) · Security (TLS)             │
├──────────────────────────────────────────────────┤
│  Codec (Encode/Decode)           Transport        │
│  每协议独立模块                    (TCP/UDP/Serial)  │
│                                                │
│  40 个协议模块（实现状态见下方）                   │
└──────────────────────────────────────────────────┘
```

### 设计思路

**微内核 + 协议 SDK。** 内核只定义接口和横切关注点（连接池、重试、熔断、事件、指标），不包含任何具体协议实现。每个协议是独立的 Go module，按需引入。

**分层解耦。** 四层抽象：

| 层 | 职责 | 核心类型 |
|----|------|---------|
| **Transport** | 底层通信信道 | `Transport` 接口 — `TCPTransport`, `UDPTransport`, `PipeTransport` |
| **Codec** | 协议编解码 | `Codec` 接口 — `Encode(*Request) ([]byte, error)` / `Decode([]byte) (*Response, error)` |
| **Pipeline** | 横切中间件 | `Middleware` — `Timeout`, `Retry`, `CircuitBreaker`, `Logger` |
| **Kernel** | 设备生命周期 | `ConnectionManager`, `ConfigRepository` |

**协议作者只需实现 `Protocol` + `Codec` 两个接口。** 传输层、连接池、重试、超时、熔断全部从 kernel 复用。

### 内核模块

| 模块 | 路径 | 说明 |
|------|------|------|
| ConnectionManager | `kernel/connection/` | 设备注册、连接池、健康检查，支持 Lazy/Eager/Pooled 三种策略 |
| ConfigRepository | `kernel/config/` | YAML/JSON 设备配置加载 |
| GatewayEngine | `kernel/gateway/` | 跨协议转换规则引擎（Modbus→MQTT 等） |
| Bridge | `kernel/bridge/` | 外部进程桥接（stdin/stdout 通信） |
| Vendor | `kernel/vendor/` | 厂商参数预设（Siemens S7, Rockwell AB 等） |
| Event | `kernel/event/` | channel-based 事件总线 |
| Metrics | `kernel/metrics/` | 指标采集接口 `Recorder`，仅内置 `NoopRecorder` 空实现（不含 Prometheus 等后端） |
| Security | `kernel/security/` | TLS 传输层安全包装 |

---

## 协议支持

实现状态说明：

- **codec**：按协议字段实现编解码，但仅覆盖下表列出的功能子集，不代表完整协议栈或通过一致性认证。
- **gateway-frame**：自定义网关二进制帧封装，不是标准协议帧，需要配套网关/适配器解析。
- **text-passthrough**：文本/CLI 命令或地址类透传，依赖外部命令行工具、网关或驱动，不解析真实协议帧。
- **raw-passthrough**：系统总线/配置空间原始字节读写。

### 工业以太网（5）

| 协议 | 状态 | 传输 | 端口 | 功能 |
|------|------|------|------|------|
| **Modbus** | codec | TCP, RTU | 502 | FC 01/02/03/04/05/06/16, CRC16, MBAP |
| **BACnet** | codec | UDP | 47808 | Who-Is/I-Am 设备发现, ReadProperty（基础帧子集） |
| **EtherNet/IP** | codec | TCP | 44818 | ENIP RegisterSession + CIP Read Tag（基础子集） |
| **OPC UA** | codec | TCP | 4840 | Binary HEL + OpenSecureChannel 基础帧（decode 返回元数据/原始字节，非完整 OPC UA 栈） |
| **PROFINET** | codec | UDP | 34964 | DCP Identify/Set + Record Data Read/Write（基础子集） |

### 现场总线（11）

| 协议 | 状态 | 传输 | 端口 | 功能 |
|------|------|------|------|------|
| **HART** | codec | Serial FSK | — | 短帧/长帧, Command 0/3, XOR 校验 |
| **CC-Link** | codec | RS-485 | — | 主从轮询, CRC-16/XMODEM |
| **DNP3** | codec | TCP, Serial | 20000 | 传输层分段/重组, Class 0 轮询, CRC-16/DNP |
| **IEC 61850** | codec | TCP | 102 | MMS Initiate/Conclude, Read/Write, BER-TLV（MMS 子集） |
| **PROFIBUS** | text-passthrough | Gateway | 2000 | ASCII 命令（`<function> <address>\r\n`）经 GatewayBridge 透传；需 CP 5611/外部网关 |
| **CANopen** | codec | CAN, Gateway | — | SDO 读/写, NMT 启停/复位, Heartbeat |
| **DeviceNet** | codec | CAN, Gateway | — | Explicit Messaging, Poll, I/O 连接 |
| **Foundation Fieldbus** | text-passthrough | Gateway | 2002 | ASCII/hex 命令透传；需 FF H1 接口卡或网关 |
| **AS-Interface** | text-passthrough | Serial/Gateway | — | ASCII/hex 命令透传；需 ASi 网关 |
| **IO-Link** | text-passthrough | Serial/Gateway | — | ASCII/hex 命令透传；需 IO-Link Master |
| **CC-Link IE** | gateway-frame | Gateway | 2005 | 自定义二进制帧（magic `0xCC1E` + CRC16）；非标准 CC-Link IE 帧，需网关 |

### IoT / 消息（2）

| 协议 | 状态 | 传输 | 端口 | 功能 |
|------|------|------|------|------|
| **MQTT** | codec | TCP | 1883 | 3.1.1 CONNECT/PUBLISH/SUBSCRIBE/PING 子集；`ws` 仅作为变体名接受，未实现 WebSocket 传输 |
| **HART-IP** | codec | TCP, UDP | 5094 | HART over TCP, 复用 HART 编解码 |

### 汽车总线（5）

| 协议 | 状态 | 传输 | 波特率 | 功能 |
|------|------|------|--------|------|
| **LIN** | codec | UART | — | 主从帧, PID 校验, Classic/Enhanced Checksum |
| **K-Line** | codec | Serial | 10400 | ISO 9141/14230, 5-baud Fast Init, OBD-II SID 01/03/09 |
| **FlexRay** | codec | CAN, Serial | — | Slot/Frame 编解码, CRC-16/XMODEM, SocketCAN + SerialBridge |
| **SAE J1850** | codec | CAN | — | PWM/VPW 编解码, Mode 01/03/0A, CRC-8 |
| **MOST** | text-passthrough | Serial | — | AT 命令（AT+READ/WRITE/STATUS）经串口/光纤适配器透传；不解析 MOST 帧 |

### 楼宇 / 照明（2）

| 协议 | 状态 | 传输 | 功能 |
|------|------|------|------|
| **DALI** | codec | Serial | 16-bit 前向帧, 8-bit 后向帧, 标准命令 (Off/Max/Dim) |
| **LonWorks** | text-passthrough | Gateway | ASCII/hex 网络变量命令透传；需 Neuron 芯片或网关 |

### 硬件桥接（12）

| 协议 | 状态 | 桥接方式 | 功能 |
|------|------|----------|------|
| **EtherCAT** | text-passthrough | CmdBridge | ethercat CLI 子命令 Upload/Download/Slaves（文本命令透传，非 CoE 帧解析） |
| **POWERLINK** | text-passthrough | CmdBridge | Read/Write/Status 子命令；文本/CLI 透传 |
| **SERCOS III** | text-passthrough | CmdBridge | Read/Write/Phase 子命令；文本/CLI 透传 |
| **SERCOS I/II** | text-passthrough | CmdBridge | Read/Write/Status；文本/CLI 透传 |
| **ControlNet** | text-passthrough | CmdBridge | Read/Write/Status；文本/CLI 透传 |
| **Interbus** | gateway-frame | GatewayBridge | 自定义网关二进制帧（非标准 Interbus 帧） |
| **WorldFIP** | gateway-frame | GatewayBridge | 自定义二进制帧（magic `0x57F1` + CRC16）；非标准 WorldFIP 帧 |
| **Lightbus** | gateway-frame | GatewayBridge | 自定义网关二进制帧（非标准 Lightbus 帧） |
| **Modbus Plus** | gateway-frame | GatewayBridge | 自定义网关二进制帧（非标准 Modbus Plus 帧） |
| **ISA100.11a** | text-passthrough | CmdBridge | Read/Write/List；文本/CLI 透传 |
| **WirelessHART** | text-passthrough | CmdBridge | Read/Write/Scan；文本/CLI 透传 |
| **SAE J1850** | codec | Serial | `variants=["serial"]`；serial 变体输出自定义 16 字节 can_frame 兼容格式，非标准 J1850 串口字节流；支持 diag_request/diag_response/mode01/mode03/mode0A/broadcast |

### 系统总线（3）

| 协议 | 状态 | 方式 | 功能 |
|------|------|------|------|
| **PCI/PCIe** | raw-passthrough | sysfs — `/sys/bus/pci/devices/<BDF>/config` | 配置空间原始读写, PipeTransport, 需 CAP_SYS_ADMIN |
| **VME/VPX** | raw-passthrough | procfs — `/proc/vme/<slot>` | 地址配置原始读写, PipeTransport, 需 vme_tsi148 模块 |
| **CompactPCI** | raw-passthrough | sysfs — `/sys/bus/pci/devices/<BDF>/config` | 配置空间原始读写；PICMG 2.0/热插拔依赖驱动，需 cpci_hotplug |

---

## 使用指南

API 参考与使用示例（安装、Modbus 读写、连接池、MQTT、Vendor 预设、网关转换、自定义协议）已移至独立文档：

> **[docs/API.md](docs/API.md) — 完整 API 参考与使用指南**
>
> 英文版：[docs/API.en.md](docs/API.en.md)

---

## 项目结构

```
industrial-protocols-go/
├── go.work                       # workspace 聚合所有模块
├── kernel/                       # 核心模块
│   ├── connection/               # ConnectionManager + 连接池
│   ├── config/                   # ConfigRepository (YAML)
│   ├── gateway/                  # GatewayEngine 协议转换
│   ├── bridge/                   # Bridge 外部进程桥接
│   ├── vendor/                   # Vendor 厂商预设
│   ├── event/                    # 事件总线
│   ├── metrics/                  # 指标接口
│   ├── security/                 # TLS 安全
│   ├── pipeline/                 # 中间件链
│   └── transport/                # TCP/UDP/Pipe 传输
│
├── protocols/                    # 40 协议模块
│   ├── ethernet/                 # 5 个工业以太网模块
│   ├── fieldbus/                 # 11 个现场总线模块
│   ├── iot/                      # 2 个 IoT/消息模块
│   ├── automotive/               # 5 个汽车总线模块
│   ├── building/                 # 2 个楼宇/照明模块
│   ├── bridge/                   # 12 个硬件桥接模块
│   └── system/                   # 3 个系统总线模块
│
├── examples/modbus_basic/        # Modbus TCP 示例
├── _tools/                       # Makefile（转发到根 Makefile）+ 辅助脚本
└── docs/superpowers/             # 设计文档
```

## 构建与测试

所有命令均在仓库根目录执行，根 `Makefile` 会遍历 `go.work` 中的所有模块（kernel、40 个协议模块与 examples）：

```bash
make build        # 编译所有模块
make vet          # 静态检查所有模块
make test         # 运行所有模块测试
make test-race    # 所有模块开启 -race 测试
make cover        # 所有模块测试覆盖率
make fmt-check    # 检查 gofmt 格式（不修改文件）
make fmt          # 格式化所有 Go 文件
```

`_tools/Makefile` 的同名目标会转发到根 `Makefile`；仓库没有按 build tag 分离的测试，`make test` 即运行全部模块测试。

## 安全提示

- 多数工业协议本身是明文且无认证的（例如 Modbus TCP、PROFINET DCP、BACnet、DNP3 明文模式；MQTT 编解码也未实现用户名/密码认证），请仅在可信工业网络中使用，或配合网络隔离/VPN，不要直接暴露到不可信网络。
- Kernel 提供 TLS 包装，但不会改变协议编解码本身。客户端可用 `security.TLSConfig(certFile, keyFile, caFile, serverName...)` 与 `security.NewSecureTransport(inner, cfg)` 将已有 `Transport` 包装为 TLS；服务端可用 `security.TLSConfigServer(certFile, keyFile, caFile)` 创建配置（`caFile` 非空时要求并校验客户端证书）。`TLSConfig` 强制最低 TLS 1.2，`caFile` 为空时使用系统根证书；`NewSecureTransport` 在 `ServerName` 为空时从 `inner.Addr()` 的主机名推导，握手超时为 10 秒，并支持通过 `SetDeadline` 传递截止时间。
- 使用 TLS 时请提供真实证书与私钥并妥善保护密钥文件，同时确认客户端校验的服务端名称（`serverName` 或传输地址主机名）。

---

## 支持我们

如果这个项目帮助到了你，欢迎打赏支持我们继续维护。

### 支付宝 / 微信

| 支付宝 | 微信 |
|--------|------|
| ![支付宝](docs/alipay.png) | ![微信](docs/weixinpay.png) |

## License

MIT — Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz
