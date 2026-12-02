# SE-001 研发进度

2026-11-29。用户已确认签收 [SE-001](task-spec.md) 的本机闭环。实施按[详细设计 v0.3](../../../docs/design/SE-001-local-ar-roundtrip.md)完成，代码复核后的 A3、A4、A5、A6 补充验收和 `409`／`422` 提示回归均通过。

## 本机闭环签收

2026-11-29，用户明确签收 SE-001 本机闭环。签收覆盖桌面 Chrome、合成摄像头和公开夹具下的 JPG／MP4 保存、关闭并重启 Go 后从同一条记录扫码播放、打印登记及换数据根目录恢复。Gemini 独立复核建议可以签收，复核未发现阻塞项。Go 全包测试、`go vet`、构建、网页 17 项单测与 TypeScript 检查通过，Chrome 全套 6/6 通过。竞态检测覆盖 Go 的 HTTP 与存储包。

- [Go 全包、检查与构建](../../../.local/evidence/se-001-a3-a6-20261129/go.log)，含真实 `COMMIT` 返回 `787`、实际漏拷 WAL 副本、并发重试与登记证据。
- [Go 竞态检测](../../../.local/evidence/se-001-a3-a6-20261129/go-race.log)及[网页单测与生产构建](../../../.local/evidence/se-001-a3-a6-20261129/web-unit-build.log)。
- [Chrome 最终全套日志](../../../.local/evidence/se-001-a3-a6-20261129/chrome-verified.log)及[运行产物](../../../.local/evidence/se-001-a3-a6-20261129/chrome-verified/)，含重启后的双色 WebGL 渲染、原库与恢复库、换目录后的请求日志。
- [丢响应重试结构化证据](../../../.local/evidence/se-001-a3-a6-20261129/browser-retry-proof.json)及[专项运行报告](../../../.local/evidence/se-001-a3-a6-20261129/chrome-retry-report.json)，记录 `201 → 200`、同一记录 ID、原幂等键及三件素材哈希。

### 四项非阻塞 P2

| 项目 | 已知状态与边界 |
| --- | --- |
| 目录诊断与关闭后错误 | 未引用目录诊断当前只查 `records.id` 并记日志，正式目录原位保留。读与登记接口关闭后返回底层数据库错误，后续可统一错误语义。若增加跨记录素材复用，再按 `record_files` 的真实引用一并判断。[目录诊断](../../../internal/library/files.go)、[读与登记](../../../internal/library/records.go) |
| `400`／`413` 的恢复提示 | 默认仍显示「重新保存」。前端预检 JPG 与 MP4 大小，服务端还有 `.mind` 等独立限额。可按业务错误码补充相应的换素材或重新准备提示。[网页错误分流](../../../web/src/save-recovery.ts)、[上传限制](../../../internal/httpapi/upload.go) |
| 恢复阶段的观测深度 | A8 已验证搬迁后的哈希、登记、真实匹配和洋红视频帧。第二段青色、响应字节和独立恢复观测 JSON 可作为补证。漏拷 WAL 用例验证了目录保留及哈希，归档日志也有保留提示，测试未将该日志文本作为独立断言。[A8 实现](../../../web/tests/roundtrip.spec.ts)、[WAL 副本测试](../../../internal/library/wal_copy_test.go) |
| 过程证据的标识 | 证据目录中的 `chrome/` 和 `chrome-final/` 是调试阶段留档。`chrome-verified/` 是通过的完整套件，`chrome-retry-proof/` 与专项 JSON 是通过的丢响应复跑。 |

后续按已确认的[设备验收计划](../../../docs/validation/iphone-fnos-acceptance-plan.md)处理 iPhone 真机扫码、fnOS 安装和真实双账号。

## E1 本机接入与测试包

2026-11-30，已构建目标为 PVE VM 100、fnOS `1.2.1102`、Linux amd64 的[原生测试 FPK](../../../.local/fnos-build/build-An0ooClA/stillecho-test-0.1.0-1-linux-amd64.fpk)，版本为 `0.1.0-1`。fnpack 1.3.3 使用 `--nosign` 本地调试选项。整包 SHA-256 为 `ab96d7062930ccd22fc73d5a8ac2c91aa28da3d01b4b1a75bd113c0c2b2208c1`。包内核对了静态 ELF、启动脚本、网页资源和 79 项源码文件指纹。[包验证结果](../../../.local/fnos-build/build-An0ooClA/verification.json)、[独立解包核对](../../../.local/evidence/e1-fnos-20261130/package-audit.log)

- 本机回环以 `local-dev` 运行，独立飞牛入口使用 `/app/stillecho-test/` 和 `${TRIM_APPDEST}/app.sock`。应用以设备实例与飞牛 UID 解析记录归属，业务数据放在 `${TRIM_PKGVAR}/library`。[构建与运行说明](../../../packaging/fnos/README.md)
- Go 全包、`go vet` 与竞态检查通过。网页单测 17 项通过，TypeScript 检查和生产构建通过，打包测试 9 项通过。冻结版二进制在 Chrome 中通过全部 7 项，含原有 6 项本机回环和 1 项模拟网关。网关用例覆盖应用前缀、Worker、同源 HTTPS Origin、视频 Range 和 A/B 隔离。[Go 日志](../../../.local/evidence/e1-fnos-20261130/go-verified.log)、[网页单测](../../../.local/evidence/e1-fnos-20261130/web-unit.log)、[Chrome 回归](../../../.local/evidence/e1-fnos-20261130/browser-final.log)、[打包测试](../../../.local/evidence/e1-fnos-20261130/packaging-tests.log)
- 现场从 E0 网页检查器读数继续。fnOS 对测试包的安装接受度、网关对 `0600` Socket 的连接权限及真实请求转发条件在 E2 确认。双账号私有记录、可信 HTTPS 和 iPhone 实扫按设备验收计划记录。

## 当前基线

- 用户已确认 TypeScript 网页端与 Go 主服务。
- 记录及素材约束见[领域模型](../../library.yaml)。模型和验收规则参考 [PRD](../../../docs/PRD.md) 与只读 [PoC 参考](../../../docs/POC_REFERENCE.md)。
- 本机 Node `v22.22.0`、npm `10.9.4`。项目本地 Go `go1.27.4 darwin/arm64` 已准备好，目录为 `.local/toolchains/go1.27.4/`，官方 SHA-256 已校验。用 `CGO_ENABLED=0` 编译并执行临时程序通过，输出 `STILLECHO_GO_TOOLCHAIN_OK`。业务依赖和正式服务构建将在实现阶段验证。[Go 官方发行页](https://go.dev/dl/)
- 当前项目尚无 Git 基线。首切片用项目内测试验证，不依赖已有分支或已部署服务。

在项目目录运行 `.local/toolchains/go1.27.4/bin/go version` 可查看已准备的工具链版本。

## Gemini 初评处理记录

| 原评审 | v0.2 处理 |
| --- | --- |
| 1 · 不确定提交与连接池 | 按提交不确定处理，正式目录原位保留，异常连接经 `driver.ErrBadConn` 丢弃。锁定驱动采用同步执行，评审假设的返回后后台继续 `COMMIT` 未获源码支持。故障注入仍需验证退出路径和后续写入。 |
| 2 · 启动、缺 WAL 与进程锁 | 库校验、内核排他锁与检查点返回值纳入契约。无引用的正式目录只记录并保留，覆盖可读旧库这一 `quick_check` 无法检测的情形。 |
| 3 · 真实扫码验收 | A1 规定从网页真实编译到重启后的同记录扫码。校验网络目标包哈希、视频来源与实际绘制缓冲区的两段视频色彩。无重编译以编译执行入口观测。 |
| 4 · 事务出口与媒体连接 | 保留既有 `BEGIN IMMEDIATE` 和逐连接 PRAGMA 要求，明确 DSN 和同连接写事务。补足提交结果不明的 HTTP 语义、独立于请求取消的提交和媒体发流前的连接收尾。 |
| 5 · 暂存收尾 | 及时回收本次未发布的暂存；明确未提交的发布目录可隔离，结果不明的正式目录原位保留。 |
| 6 · 接口与媒体细节 | 明确入口相对 URL、幂等头、Host 与 Origin、授权及 Range 顺序、重试保持字节和 MP4 `ftyp` 校验。SE-001 未登记记录可从详情试扫，通用多目标扫一扫范围留到相应切片确认。 |

复核时用本机 SQLite 3.51.2 在临时目录验证 WAL 假设。保留 WAL 的原库有 1 条已提交记录，只复制主库的副本仍通过 `quick_check`，但查到 0 条。该实验用于校验设计假设，锁定 Go 驱动的事务故障注入和 Chrome 端到端验收仍在实现阶段。

## Gemini 二轮评审处理

| 细节 | 实施决定 |
| --- | --- |
| 检查点的成功条件 | 读取三列，排除负值、忙和未完全检查点，再核对关库后的 WAL 大小。 |
| 回环入口 | 所有方法校验 Host，写请求按本次已验证的入口比对 Origin，允许合法 `localhost` 入口。 |
| 已发布但明确回滚 | 从未发起 `COMMIT` 且确认回滚时回收当次新目录。回滚使用独立短上下文。提交结果不明仍保留目录原位。 |
| 重启证明 | 捕获新 Go 进程收到的媒体请求，结合浏览器中的真实响应和编译调用探针。Worker 数只用于诊断，识别引擎的内部 Worker 组织可以独立变化。 |

浏览器使用 MindAR 1.2.5 的编译和识别路径。npm 审计报告的 4 项告警来自 `mind-ar → canvas → @mapbox/node-pre-gyp → tar` 的安装依赖链。`web/.npmrc` 禁用了依赖安装脚本，正式 Go 服务提供已构建网页文件，当前本地 `canvas` 目录没有原生 `.node` 文件。

## 实现任务图

| 任务 | 依赖 | 建议文件位置 | 接口和验证 |
| --- | --- | --- | --- |
| T1 记录模型与持久化 | 无 | `internal/library/` | 保存成套媒体和 SQLite 映射，支持同键重试与独立登记。用本地临时库验证重启、失败和数据根目录迁移。 |
| T2 TypeScript 网页与 AR 功能 | 无，可用契约夹具并行 | `web/src/` | 导入页产生规格约定的 multipart 请求，扫码页通过受控的目标与视频 URL 读取已保存记录。复用原型的编译、识别和释放相机逻辑。 |
| T3 Go HTTP 服务 | T1 | `cmd/stillecho/`、`internal/httpapi/` | 对接规格中的记录、登记、媒体路径。授权完成后提供视频 Range，验证错误响应和主体隔离。 |
| T4 真实浏览器闭环 | T2、T3 | `web/tests/` | 用非私人测试素材和合成摄像头验证导入、重开、匹配、播放、登记及停止。 |

执行顺序为 T1 与 T2 并行，随后完成 T3，最后用 T4 串起整个流程。文件布局为实施建议，以实际代码职责和依赖为准。

## 本机验证结果

- Go 全包测试和 `go vet ./...` 通过。SQLite 测试覆盖并发幂等、提交反馈丢失、回滚失败后续写、发布阶段连接取消、缺库与旧快照保留、重复实例和实际进程强杀。HTTP 测试覆盖回环来源、失败上传清理、媒体授权及 Range。
- 网页 13 项单元测试、TypeScript 检查和 Vite 生产构建通过。正式网页和 Go 本机可执行文件可按 [README](../../../README.md) 启动。
- 最终 Chrome 端到端测试 1/1 通过，用时 35.2 秒。通过表单真实编译保存后重启 Go，在新浏览器上下文读取同一记录。扫码阶段编译入口零调用，捕获两种不同颜色的视频像素，验证流来自保存的 MP4。丢失目标后暂停，重新识别后恢复。
- 同一端到端运行通过相机拒绝、迟到授权、识别 Worker 故障、再次扫描及页面隐藏释放资源。完成登记后将停服主库与三件素材恢复至新根目录，核对哈希、登记时间和真实扫码渲染。[验收实现](../../../web/tests/roundtrip.spec.ts)

本次使用桌面 Chrome、合成摄像头和公开夹具。iPhone 实体相机、fnOS 安装及双账号入口是后续设备验收项。物理断电另行验证。

## 代码复核后的补充验收

2026-11-29。按 Gemini 代码复核后核实的缺口补测。Go 生产逻辑未改动，网页保存状态按 HTTP 状态与业务错误码区分恢复方式。

| 编号 | 本机实测结果 |
| --- | --- |
| A3 安全重试 | 真实 HTTP handler、SQLite 与目标校验器接通后，同键异内容并发得到一笔 `201`、一笔 `409`，同键同内容 8 路并发仅创建一条记录。Chrome 通过测试回环代理向真实 Go 逐字节转发上传。Go 返回完整 `201` 后只向网页转发不完整正文。网页手动重试得到同一记录的 `200`，两次幂等键和三份素材 SHA-256 一致，全程只编译一次，库内一条记录且暂存为空。[HTTP 并发验收](../../../internal/httpapi/integration_test.go)、[浏览器重试用例](../../../web/tests/import.spec.ts) |
| A4 输入与中断 | 真实 handler 拒绝六种无效幂等头、非法目标和中断上传。实际流式读超限分别覆盖未知长度的 4 MiB 字段限额和 149 MiB 请求总限额，返回 `413` 后没有遗留半成品。现有 MP4 夹具用于 Chrome 的 `mp42` 路径，HTTP 验收将同一可播放视频的主品牌改为 `isom` 后上传并逐字节读回。Chrome 先截留旧封面真实编译的结果，换成旋转封面再投递旧结果，最终只提交一次，且落盘的是新封面及新目标。[限额与清理测试](../../../internal/httpapi/integration_limits_test.go)、[编译换封面用例](../../../web/tests/import.spec.ts) |
| A5 崩溃与恢复 | 通过延迟外键约束让 SQLite 实际执行 `COMMIT` 后报 `787`，首次提交涉及的三张表均为空，发布目录及三件哈希原位保留，原键重试新建。真实漏拷 WAL 用例中源库一条记录、未合入 WAL 为 20,632 字节。仅复制主库与素材后，副本 `quick_check` 通过且记录为零，三件文件仍在原位并通过哈希核对。另覆盖提交结果丢失后的异内容冲突、回滚失败后的原键重试、非空旁文件阻止建库及外键违规拒启。[提交故障回归](../../../internal/library/acceptance_recovery_test.go)、[WAL 副本回归](../../../internal/library/wal_copy_test.go) |
| A6 登记与隔离 | 8 路并发登记都返回同一首次时间。藉由测试注入的两个成员，真实 SQLite 保持列表、详情、登记及三类媒体的隔离，覆盖 `GET`、`HEAD` 与视频 Range。无权登记不改变拥有者记录，原 Chrome 重启用例仍验证登记时间持续有效。[HTTP 登记与成员隔离](../../../internal/httpapi/integration_test.go) |

`409` 与 `422 INVALID_MIND` 清除旧准备结果，由用户明确点击「重新准备并保存」。封面或视频不合法时提示重新选择，网络错误或不明确的服务失败仍可同键原样重试。网页测试注入 `409`／`422` 验证交互与恢复操作，真实冲突和无效输入由 HTTP 集成回归独立验证。[网页恢复策略](../../../web/src/save-recovery.ts)

本次 Go 全包测试、`go vet`、本机二进制构建和 HTTP／资料库竞态检测通过。网页单测 17/17 通过，TypeScript 检查及生产构建通过。完整 Chrome 套件 6/6 通过，包含原有的重启后 WebGL 两段视频渲染与换根目录恢复。[Go 全量日志](../../../.local/evidence/se-001-a3-a6-20261129/go.log)、[Go 竞态日志](../../../.local/evidence/se-001-a3-a6-20261129/go-race.log)、[网页单测与构建日志](../../../.local/evidence/se-001-a3-a6-20261129/web-unit-build.log)、[Chrome 全套日志](../../../.local/evidence/se-001-a3-a6-20261129/chrome-verified.log)、[Chrome 本机证据目录](../../../.local/evidence/se-001-a3-a6-20261129/chrome-verified/)

丢响应用例另用 JSON reporter 单独复跑并归档。结构化记录确认 `201 → 200`、同一记录 ID、两次提交的键及三件文件哈希相等，并只读对照该次运行的 SQLite 和实际素材文件。[丢响应重试结构化证据](../../../.local/evidence/se-001-a3-a6-20261129/browser-retry-proof.json)、[专项运行报告](../../../.local/evidence/se-001-a3-a6-20261129/chrome-retry-report.json)
