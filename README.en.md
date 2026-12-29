English | [中文](README.md) | [한국어](docs/translations/ko/README.md) | [Русский](docs/translations/ru/README.md) | [Deutsch](docs/translations/de/README.md) | [Français](docs/translations/fr/README.md) | [Español](docs/translations/es/README.md) | [Português](docs/translations/pt/README.md) | [हिन्दी](docs/translations/hi/README.md) | [العربية](docs/translations/ar/README.md) | [বাংলা](docs/translations/bn/README.md) | [Bahasa Indonesia](docs/translations/id/README.md) | [日本語](docs/translations/ja/README.md)

# Industrial Protocols Go

Go industrial network communication protocol suite — layered + middleware architecture with 40 protocol modules. Implementation depth varies: 19 field-level codecs (covering the feature subsets listed below, not full conformance), 5 custom gateway binary frame codecs, 13 text/CLI passthrough modules, and 3 raw passthrough modules; see protocol support status below.

> Reference PHP implementation: [github.com/erikwang2013/industrial-protocols](https://github.com/erikwang2013/industrial-protocols)

---

## Project Design

### Architecture Layers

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
│  Per-protocol modules            (TCP/UDP/Serial)  │
│                                                │
│  40 protocol modules (mixed status — see below)   │
└──────────────────────────────────────────────────┘
```

### Design Philosophy

**Micro-kernel + Protocol SDK.** The kernel defines only interfaces and cross-cutting concerns (connection pooling, retry, circuit breaker, events, metrics), and contains no concrete protocol implementations. Each protocol is an independent Go module, imported on demand.

**Layered decoupling.** Four abstraction layers:

| Layer | Responsibility | Core Types |
|----|------|---------|
| **Transport** | Low-level communication channel | `Transport` interface — `TCPTransport`, `UDPTransport`, `PipeTransport` |
| **Codec** | Protocol encode/decode | `Codec` interface — `Encode(*Request) ([]byte, error)` / `Decode([]byte) (*Response, error)` |
| **Pipeline** | Cross-cutting middleware | `Middleware` — `Timeout`, `Retry`, `CircuitBreaker`, `Logger` |
| **Kernel** | Device lifecycle | `ConnectionManager`, `ConfigRepository` |

**Protocol authors only need to implement `Protocol` + `Codec`.** Transport layer, connection pool, retry, timeout, and circuit breaker are all reused from the kernel.

### Kernel Modules

| Module | Path | Description |
|------|------|------|
| ConnectionManager | `kernel/connection/` | Device registration, connection pool, health checks; supports Lazy/Eager/Pooled strategies |
| ConfigRepository | `kernel/config/` | YAML/JSON device configuration loading |
| GatewayEngine | `kernel/gateway/` | Cross-protocol transformation rule engine (Modbus→MQTT, etc.) |
| Bridge | `kernel/bridge/` | External process bridging (stdin/stdout communication) |
| Vendor | `kernel/vendor/` | Vendor parameter presets (Siemens S7, Rockwell AB, etc.) |
| Event | `kernel/event/` | Channel-based event bus |
| Metrics | `kernel/metrics/` | Metrics collection `Recorder` interface; only the `NoopRecorder` no-op is built in (no Prometheus or other backend) |
| Security | `kernel/security/` | TLS transport-layer security wrapper |

---

## Protocol Support

Status legend:

- **codec**: Implements field-level encode/decode for the feature subset listed below; not a full protocol stack and not conformance-certified.
- **gateway-frame**: Custom binary framing for a gateway; not the standard protocol frame and requires a matching gateway/adapter.
- **text-passthrough**: Text/CLI command or address passthrough; relies on an external CLI tool, gateway, or driver and does not parse real protocol frames.
- **raw-passthrough**: Raw byte reads/writes to system bus/config space.

### Industrial Ethernet (5)

| Protocol | Status | Transport | Port | Features |
|------|------|------|------|------|
| **Modbus** | codec | TCP, RTU | 502 | FC 01/02/03/04/05/06/16, CRC16, MBAP |
| **BACnet** | codec | UDP | 47808 | Who-Is/I-Am device discovery, ReadProperty (basic frame subset) |
| **EtherNet/IP** | codec | TCP | 44818 | ENIP RegisterSession + CIP Read Tag (basic subset) |
| **OPC UA** | codec | TCP | 4840 | Binary HEL + OpenSecureChannel basic frames (decode returns metadata/raw bytes; not a full OPC UA stack) |
| **PROFINET** | codec | UDP | 34964 | DCP Identify/Set + Record Data Read/Write (basic subset) |

### Fieldbus (11)

| Protocol | Status | Transport | Port | Features |
|------|------|------|------|------|
| **HART** | codec | Serial FSK | — | Short/long frames, Command 0/3, XOR checksum |
| **CC-Link** | codec | RS-485 | — | Master-slave polling, CRC-16/XMODEM |
| **DNP3** | codec | TCP, Serial | 20000 | Transport-layer segmentation/reassembly, Class 0 polling, CRC-16/DNP |
| **IEC 61850** | codec | TCP | 102 | MMS Initiate/Conclude, Read/Write, BER-TLV (MMS subset) |
| **PROFIBUS** | text-passthrough | Gateway | 2000 | ASCII command (`<function> <address>\r\n`) passthrough via GatewayBridge; requires CP 5611/external gateway |
| **CANopen** | codec | CAN, Gateway | — | SDO read/write, NMT start/stop/reset, Heartbeat |
| **DeviceNet** | codec | CAN, Gateway | — | Explicit Messaging, Poll, I/O connections |
| **Foundation Fieldbus** | text-passthrough | Gateway | 2002 | ASCII/hex command passthrough; requires FF H1 interface card or gateway |
| **AS-Interface** | text-passthrough | Serial/Gateway | — | ASCII/hex command passthrough; requires ASi gateway |
| **IO-Link** | text-passthrough | Serial/Gateway | — | ASCII/hex command passthrough; requires IO-Link Master |
| **CC-Link IE** | gateway-frame | Gateway | 2005 | Custom binary frame (magic `0xCC1E` + CRC16); not standard CC-Link IE framing, requires a gateway |

### IoT / Messaging (2)

| Protocol | Status | Transport | Port | Features |
|------|------|------|------|------|
| **MQTT** | codec | TCP | 1883 | 3.1.1 CONNECT/PUBLISH/SUBSCRIBE/PING subset; `ws` is accepted only as a variant name, WebSocket transport is not implemented |
| **HART-IP** | codec | TCP, UDP | 5094 | HART over TCP, reuses HART codec |

### Automotive Bus (5)

| Protocol | Status | Transport | Baud Rate | Features |
|------|------|------|--------|------|
| **LIN** | codec | UART | — | Master-slave frames, PID verification, Classic/Enhanced Checksum |
| **K-Line** | codec | Serial | 10400 | ISO 9141/14230, 5-baud Fast Init, OBD-II SID 01/03/09 |
| **FlexRay** | codec | CAN, Serial | — | Slot/Frame encode/decode, CRC-16/XMODEM, SocketCAN + SerialBridge |
| **SAE J1850** | codec | CAN | — | PWM/VPW encode/decode, Mode 01/03/0A, CRC-8 |
| **MOST** | text-passthrough | Serial | — | AT commands (AT+READ/WRITE/STATUS) through a serial/optical adapter; does not parse MOST frames |

### Building / Lighting (2)

| Protocol | Status | Transport | Features |
|------|------|------|------|
| **DALI** | codec | Serial | 16-bit forward frames, 8-bit backward frames, standard commands (Off/Max/Dim) |
| **LonWorks** | text-passthrough | Gateway | ASCII/hex network-variable command passthrough; requires Neuron chip or gateway |

### Hardware Bridge (12)

| Protocol | Status | Bridge Type | Features |
|------|------|----------|------|
| **EtherCAT** | text-passthrough | CmdBridge | ethercat CLI subcommands Upload/Download/Slaves (text command passthrough, not CoE frame parsing) |
| **POWERLINK** | text-passthrough | CmdBridge | Read/Write/Status subcommands; text/CLI passthrough |
| **SERCOS III** | text-passthrough | CmdBridge | Read/Write/Phase subcommands; text/CLI passthrough |
| **SERCOS I/II** | text-passthrough | CmdBridge | Read/Write/Status; text/CLI passthrough |
| **ControlNet** | text-passthrough | CmdBridge | Read/Write/Status; text/CLI passthrough |
| **Interbus** | gateway-frame | GatewayBridge | Custom gateway binary frame (not standard Interbus framing) |
| **WorldFIP** | gateway-frame | GatewayBridge | Custom binary frame (magic `0x57F1` + CRC16); not standard WorldFIP framing |
| **Lightbus** | gateway-frame | GatewayBridge | Custom gateway binary frame (not standard Lightbus framing) |
| **Modbus Plus** | gateway-frame | GatewayBridge | Custom gateway binary frame (not standard Modbus Plus framing) |
| **ISA100.11a** | text-passthrough | CmdBridge | Read/Write/List; text/CLI passthrough |
| **WirelessHART** | text-passthrough | CmdBridge | Read/Write/Scan; text/CLI passthrough |
| **SAE J1850** | codec | Serial | `variants=["serial"]`; the serial variant outputs a custom 16-byte can_frame-compatible format, not standard J1850 serial byte stream; supports diag_request/diag_response/mode01/mode03/mode0A/broadcast |

### System Bus (3)

| Protocol | Status | Method | Features |
|------|------|------|------|
| **PCI/PCIe** | raw-passthrough | sysfs — `/sys/bus/pci/devices/<BDF>/config` | Raw config space read/write, PipeTransport, requires CAP_SYS_ADMIN |
| **VME/VPX** | raw-passthrough | procfs — `/proc/vme/<slot>` | Raw address-config read/write, PipeTransport, requires vme_tsi148 module |
| **CompactPCI** | raw-passthrough | sysfs — `/sys/bus/pci/devices/<BDF>/config` | Raw config space read/write; PICMG 2.0/hot-plug depends on driver, requires cpci_hotplug |

---

## Usage Guide

The full API reference and usage examples (installation, Modbus read/write, connection pool, MQTT, Vendor presets, gateway transformation, custom protocols) have moved to a standalone document:

> **[docs/API.en.md](docs/API.en.md) — Complete API Reference & Usage Guide**
>
> Chinese version: [docs/API.md](docs/API.md)

---

## Project Structure

```
industrial-protocols-go/
├── go.work                       # workspace aggregates all modules
├── kernel/                       # core module
│   ├── connection/               # ConnectionManager + connection pool
│   ├── config/                   # ConfigRepository (YAML)
│   ├── gateway/                  # GatewayEngine protocol transformation
│   ├── bridge/                   # Bridge external process bridging
│   ├── vendor/                   # Vendor presets
│   ├── event/                    # Event bus
│   ├── metrics/                  # Metrics interface
│   ├── security/                 # TLS security
│   ├── pipeline/                 # Middleware chain
│   └── transport/                # TCP/UDP/Pipe transport
│
├── protocols/                    # 40 protocol modules
│   ├── ethernet/                 # 5 industrial Ethernet modules
│   ├── fieldbus/                 # 11 fieldbus modules
│   ├── iot/                      # 2 IoT/Messaging modules
│   ├── automotive/               # 5 automotive bus modules
│   ├── building/                 # 2 building/lighting modules
│   ├── bridge/                   # 12 hardware bridge modules
│   └── system/                   # 3 system bus modules
│
├── examples/modbus_basic/        # Modbus TCP example
├── _tools/                       # Makefile (delegates to root Makefile) + helper scripts
└── docs/superpowers/             # Design documentation
```

## Build and Test

Run all commands from the repository root; the root `Makefile` iterates over every module in `go.work` (kernel, 40 protocol modules, and examples):

```bash
make build        # Build all modules
make vet          # Vet all modules
make test         # Run all module tests
make test-race    # Run all module tests with -race
make cover        # Test coverage for all modules
make fmt-check    # Check gofmt formatting (does not modify files)
make fmt          # Format all Go files
```

The same targets in `_tools/Makefile` delegate to the root `Makefile`; there are no build-tag-separated tests in this repository, and `make test` runs all module tests.

## Security Notes

- Most industrial protocols are plaintext and unauthenticated by nature (e.g., Modbus TCP, PROFINET DCP, BACnet, DNP3 cleartext mode; the MQTT codec also does not implement username/password authentication). Use them only on trusted industrial networks or with network isolation/VPN, and do not expose them directly to untrusted networks.
- The kernel provides TLS wrapping without changing protocol codecs. For clients, wrap an existing `Transport` with `security.TLSConfig(certFile, keyFile, caFile, serverName...)` and `security.NewSecureTransport(inner, cfg)`; server-side configs can be created with `security.TLSConfigServer(certFile, keyFile, caFile)` (`caFile` non-empty requires and verifies client certificates). `TLSConfig` enforces a TLS 1.2 minimum and `caFile` empty uses system roots; `NewSecureTransport` derives `ServerName` from the host in `inner.Addr()` when it is empty, applies a 10-second handshake timeout, and supports deadline propagation via `SetDeadline`.
- When using TLS, provide real certificates and protect private keys; also ensure the client validates the expected server name (`serverName` or the transport address host).

---

## Support Us

If this project has helped you, feel free to tip us to support continued maintenance.

### Alipay / WeChat Pay

| Alipay | WeChat Pay |
|--------|------|
| ![Alipay](docs/alipay.png) | ![WeChat Pay](docs/weixinpay.png) |

## License

MIT — Copyright (c) 2026 erik <erik@erik.xyz> — https://erik.xyz
