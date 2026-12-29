# 测试报告 — industrial-protocols-go

日期：2026-12-29
基线：`main` 分支提交 `9443873`（`fix: 内核传输/桥接/连接并发与协议编解码修复；发布 v1.1.5`）之后的审计修复改动（2026-12-29，随 v1.1.6 提交发布）
范围：Go 多模块工作区（`go.work`，42 个模块：kernel、40 个 protocols 模块、examples/modbus_basic）
执行方式：在仓库根目录执行根 `Makefile` 目标（逐个模块遍历）；执行全量测试前已运行 `go clean -testcache`。

## 1. 总体结果

| 检查项 | 命令 | 结果 |
|---|---|---|
| 构建 | `make build` | 通过（42/42 模块） |
| 静态检查 | `make vet` | 通过（42/42 模块，无告警） |
| 格式检查 | `make fmt-check` | 通过（`gofmt -l` 无输出） |
| 单元测试 | `make test` | 通过（51 个含测试包 `ok`；`examples/modbus_basic` 无测试文件） |
| 竞态测试 | `make test-race` | 通过（42/42 模块，51 个含测试包 `ok`） |
| 覆盖率 | `make cover` | 通过（51 个含测试包输出覆盖率；示例包无测试，0.0%） |

- 测试文件：**108** 个 `*_test.go`（kernel 28 个、protocols 80 个）。
- 顶层测试函数：**807** 个 `func Test...`（kernel 140、protocols 667）；`grep` 统计与逐模块 `go test -list '^Test'` 结果一致。
- 平均语句覆盖率：**82.7%**（51 个含测试包覆盖率的算术平均值）；`examples/modbus_basic` 无测试文件、覆盖率 0.0%，不计入平均值。
- 覆盖率最低的模块：`building/lonworks`、`fieldbus/asinterface`、`fieldbus/foundationfieldbus`、`fieldbus/iolink` 均为 33.3%；其次为 `bridge/interbus` 53.8%、`bridge/modbusplus` 55.4%、`bridge/lightbus` 56.6%、`automotive/flexray` 62.9%、`fieldbus/canopen` 65.2%、`kernel` 70.4%、`automotive/saej1850` 71.2%、`ethernet/modbus` 76.8%。

## 2. 各模块覆盖率

### kernel（11 个包）

| 包 | 覆盖率 |
|---|---|
| `kernel` | 70.4% |
| `kernel/bridge` | 80.3% |
| `kernel/config` | 91.1% |
| `kernel/connection` | 79.6% |
| `kernel/event` | 100.0% |
| `kernel/gateway` | 88.3% |
| `kernel/metrics` | 100.0% |
| `kernel/pipeline` | 91.2% |
| `kernel/security` | 79.6% |
| `kernel/transport` | 85.6% |
| `kernel/vendor` | 95.8% |

### protocols（40 个包）

| 模块 | 覆盖率 | 模块 | 覆盖率 |
|---|---|---|---|
| `automotive/flexray` | 62.9% | `automotive/kline` | 93.3% |
| `automotive/lin` | 94.6% | `automotive/most` | 100.0% |
| `automotive/saej1850` | 71.2% | `bridge/controlnet` | 100.0% |
| `bridge/ethercat` | 100.0% | `bridge/interbus` | 53.8% |
| `bridge/isa100` | 94.1% | `bridge/lightbus` | 56.6% |
| `bridge/modbusplus` | 55.4% | `bridge/powerlink` | 97.3% |
| `bridge/safej1850` | 90.7% | `bridge/sercos` | 97.5% |
| `bridge/sercos1` | 94.6% | `bridge/wirelesshart` | 94.1% |
| `bridge/worldfip` | 87.1% | `building/dali` | 92.9% |
| `building/lonworks` | 33.3% | `ethernet/bacnet` | 89.0% |
| `ethernet/ethernetip` | 96.0% | `ethernet/modbus` | 76.8% |
| `ethernet/opcua` | 88.9% | `ethernet/profinet` | 92.3% |
| `fieldbus/asinterface` | 33.3% | `fieldbus/canopen` | 65.2% |
| `fieldbus/cclink` | 96.2% | `fieldbus/cclinkie` | 88.8% |
| `fieldbus/devicenet` | 87.7% | `fieldbus/dnp3` | 93.2% |
| `fieldbus/foundationfieldbus` | 33.3% | `fieldbus/hart` | 96.9% |
| `fieldbus/iec61850` | 92.8% | `fieldbus/iolink` | 33.3% |
| `fieldbus/profibus` | 81.5% | `iot/hartip` | 88.9% |
| `iot/mqtt` | 91.1% | `system/cpci` | 87.8% |
| `system/pci` | 87.8% | `system/vme` | 87.8% |

> `examples/modbus_basic` 为示例程序，无 `*_test.go`，`make cover` 输出 `coverage: 0.0% of statements`。

## 3. pci / cpci / vme 硬件测试与跳过逻辑

- 三个模块均包含 codec 单元测试、驱动接口与参数校验测试，以及真实设备探测测试；本机无对应硬件/驱动或权限时，探测测试通过 `t.Skip` 跳过而不是失败。
- `protocols/system/pci/pci_test.go` 的 `TestNewPCIDriverMissingDevice` 使用不存在的 BDF `0000:ff:1f.7` 调用 `NewPCIDriver`：
  - `err == nil`（设备存在）或 `errors.Is(err, os.ErrNotExist)` / `errors.Is(err, os.ErrPermission)` 时调用 `t.Skip` / `t.Skipf`；
  - 其他错误调用 `t.Fatalf`。
- `protocols/system/cpci/cpci_test.go` 的 `TestNewCPCIDriverMissingDevice` 采用相同逻辑（`NewCPCIDriver("0000:ff:1f.7")`）。
- `protocols/system/vme/vme_test.go` 的 `TestNewVMEDriverMissingDevice` 尝试打开 slot 0：设备存在或返回 `os.ErrNotExist` / `os.ErrPermission` 时跳过；非法 slot 由 `TestNewVMEDriverRejectsSlotOutOfRange` 单独覆盖。
- 本次运行三个 `TestNew*MissingDevice` 均为 `SKIP`，其余测试为 `PASS`；三个模块覆盖率均为 87.8%。覆盖率主要来自编解码、参数校验和不可用硬件的错误分支，**不代表真实硬件 I/O 路径已验证**。

## 4. 本次修复摘要

- **构建与仓库基础设施**：新增根 `Makefile` 统一遍历 42 个模块（`build`/`vet`/`test`/`test-race`/`cover`/`fmt`/`fmt-check`），`_tools/Makefile` 转发同名目标；新增 GitHub Actions CI；`.gitignore` 忽略编译产物并从 Git 索引移除已跟踪的 `examples/modbus_basic/modbus_basic`；修正 `examples/modbus_basic/go.mod` 与 `protocols/iot/hartip/go.mod` 的内部依赖版本。
- **发布脚本**：`scripts/release.sh` 增加所有 `go.mod` 内部 `require` 版本校验、tag 收集和仅推送本次创建 tag 的逻辑，并修正标题 `v` 前缀处理；已通过 mock git 场景测试。
- **内核并发与正确性**：修复传输、桥接、连接池/管理器、事件总线、配置、网关、厂商预设中的并发/生命周期/空值/边界问题；`JitterBackoff` 使用真随机 `[d/2, 3d/2)`；`CircuitBreaker` 半开状态仅放行单个探测请求且 context 取消/超时不记为失败；`Timeout` 配合 `DeadlineSetter` / `SetDeadline` / `DeadlineFromContext` 传递截止时间；TLS 增加 `TLSConfigServer`、`ServerName` 自动推导与截止时间透传；明确 `kernel/metrics` 仅提供 noop `Recorder`。
- **协议编解码与校验**：修复多个协议的帧解析越界、长度/校验和与参数校验问题；超长负载改为返回错误而非静默截断（如 DeviceNet、FlexRay、SAE J1850、`safej1850`）；CAN 相关协议统一使用 16 字节 `can_frame` 编解码；`protocols/bridge/safej1850` 从占位改为 `serial` 变体编解码（输出自定义 16 字节 `can_frame` 兼容格式，非标准 J1850 串口字节流）；Modbus `Address` 明确为原始 PDU 地址 0-65535 十进制字符串，不做 4xxxx/3xxxx 换算。
- **测试**：补充大量 `*_extra_test.go` 覆盖异常路径、边界和并发；顶层测试函数由旧报告的 659 个增至 807 个，全模块 `make test` 与 `make test-race` 通过。
- **文档与示例**：`README.md` / `README.en.md` 协议状态与计数更新为 19 codec + 5 gateway-frame + 13 text-passthrough + 3 raw-passthrough = 40，移除 placeholder 类别；`docs/API.md` / `docs/API.en.md` 明确 Modbus 原始地址约定、补充 TLS 与 `ReadyHandler` 新签名文档；全部 130 个协议/翻译 README 的 `ReadyHandler` 示例统一为 3 返回值并带 `defer closeFn()`；删除旧报告中“并行测试写入期间多次重跑”等不实表述。

## 5. 遗留风险与说明

1. **低覆盖率模块**：`lonworks` / `asinterface` / `foundationfieldbus` / `iolink`（33.3%）、`interbus`（53.8%）、`modbusplus`（55.4%）、`lightbus`（56.6%）、`flexray`（62.9%）、`canopen`（65.2%）、`kernel`（70.4%）、`saej1850`（71.2%）、`modbus`（76.8%）仍有较多分支未覆盖，建议后续继续补充异常路径测试。
2. **硬件依赖路径未验证**：`pci` / `cpci` / `vme` 在无硬件时探测测试 `t.Skip`；串口/CAN/硬件桥接类协议依赖外部设备或驱动，当前单元测试主要验证编解码、命令构造、错误处理和 Bridge 接口，未做真实设备联调。
3. **实现深度**：各协议仅覆盖 README 所列功能子集；`gateway-frame`、`text-passthrough` 和 `safej1850` 的 `serial` 变体为自定义/透传格式，不能视为完整标准协议栈或一致性认证。
4. **发布状态**：本次基线上的全部改动已随 `v1.1.6` 提交发布；根 `Makefile`、CI 配置等随该提交入库。
