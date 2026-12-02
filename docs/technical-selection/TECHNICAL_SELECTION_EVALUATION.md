# 映忆 StillEcho 技术选型综合评估

整理日期为 2026-11-29，版本为 v0.4，主服务与前端语言已裁定。

本文综合 [Claude 原始评估](claude-evaluation.md)、[Gemini 原始评估](gemini-evaluation.md) 和 Codex 的源码及官方资料复核，服务于 [一期 PRD](../PRD.md)。两份原始报告按原始内容接续，其旧项目名和 PoC 路径按 [来源说明](../POC_REFERENCE.md) 解读。

## 一 建议与裁定范围

**2026-11-29 用户裁定采用 TypeScript 网页端和 Go 主服务。** 沿用浏览器 AR，优先考虑 SQLite 与独立媒体工具。程序与家庭相册迁移需要分别验证，后者依赖应用独立保存归属、共享关系和素材映射。下文保留 Node.js 与 Go 的对照作为决策依据。设计与研发以[一期架构](../design/phase-1-architecture.md)为入口。

一期包形态单独判断。需要频繁从多个个人目录或存储池导入时先看原生 FPK。导入根目录固定且更重视固定媒体依赖时，也可优先比较 Docker 型 FPK。

接下来需要厘清两个用户体验要求。一是 Live Photo 是否必须在 iPhone 批量选一次，就得到与打印件对应的编辑后封面及动态资源。二是家人扫码时是否可以从当前相册或纸质册入口开始。前者决定是否需要原生导入能力，后者决定一期是否要评估跨相册候选检索。

| 决策 | 当前建议 | 尚需确认的条件 |
| --- | --- | --- |
| 前端与扫描 | TypeScript，按需复用 MindAR 与 Three.js 现有模块 | 多目标和正式入口的手机实测 |
| NAS 主服务 | Go，用户已确认 | 目标平台构建以及需随包分发的编译、媒体依赖 |
| 部署 | 多目录动态授权时优先原生 FPK，固定导入根目录且重视环境复现时优先比较 Docker | 目标目录、容器挂载、运行时、增量升级与恢复对照 |
| 元数据 | 优先评估 SQLite，媒体保存为文件 | 驱动兼容、并发写入、一致备份和恢复 |
| 识别目标编译 | 浏览器单张路径作为对照，NAS 独立编译进程作为批量候选 | 编译性能、关闭页面后能否继续、原生依赖和生成物识别正确性 |
| 媒体工具 | FFmpeg / libheif 等外部工具 | 目标架构构建、HEIC 解码、色彩方向和精确抽帧 |
| 手机原生能力 | 按完整 Live Photo 导入的验证结果决定 | 已修改封面、配对资源、宿主接口与分发方式 |

## 二 产品条件与证据基线

应用名称为「映忆 / StillEcho」，正式目录为 `stillecho`。家庭成员共用同一台飞牛 NAS，各自使用不同飞牛账号。产品覆盖伴侣的婚姻、共同经历、日常生活和孩子成长。语音及文字纪念属于二期需求池。

一期包含手机素材、飞牛目录素材与待验证的飞牛相册流程 B，支持 Live Photo、视频裁剪与封面、个人及共享 AR 相册、批量登记、重复图片处理、扫描播放和可配置备份。应用不设置照片张数额度，识别引擎的活动目标容量仍需验证。

已有证据来自原型及用户反馈。

- iPhone 12 Pro、iOS 26.3.1、Safari 使用预载的 `IMG_0676` JPG 和原配对 MOV 完成扫屏播放，用户另确认覆膜打印件识别成功。
- `IMG_0660.MOV` 在 4.62 秒处显示的截图可以扫屏识别并播放原视频。4.62 秒为截图时点。
- PoC 锁定 MindAR 1.2.5、Three.js 0.160.1，含浏览器编译、相机生命周期及视频纹理修复。预载路径从服务端取 JPG 和视频，网页本地调用 `prepareTarget()`。手机反馈覆盖单张试扫的完整结果，手机单张耗时、批量吞吐及多目标容量尚无量化数据。单张 12.8 秒、产物 537,749 字节来自 Mac Chrome 的特定样本，供后续基准对照。见 [PoC 验证与源码参考](../POC_REFERENCE.md)。

目标 NAS 的型号、架构、内存、fnOS 和飞牛 App 版本、可安装运行时及家庭 HTTPS 入口尚待核对。上述原型证据用于识别可复用能力，后续产品验收需覆盖 NAS 和多用户场景。

## 三 TypeScript / Node.js 与 Go 对照

以下是 Codex 的工程判断，具体资源指标需要使用相同实现和工作负载测量。

| 维度 | A TypeScript / Node.js | B Go |
| --- | --- | --- |
| 业务开发 | 前后端可共用类型和运行时校验规则，同一工具链调试。原型主要复用网页 AR，两种方案都要新写业务后端 | 前端仍用 TypeScript，需借 API 契约同步请求和响应结构。维护 Go 与 TypeScript 两套构建，核心服务可缩小依赖面 |
| 原生发布 | 可依赖平台 Node 或随包分发，需核对目标架构、系统库和原生模块。官方也提供将应用打入 Node 二进制的 SEA 机制 | 用无 cgo 的依赖组合按目标系统和 CPU 架构构建，Go runtime 随可执行文件。前端构建产物可用 `embed` 放进主程序 |
| SQLite | 可评估 `node:sqlite` 避免第三方原生扩展，按目标 Node 版本核验 API、同步写入开销、WAL 和备份 | 如选 `modernc.org/sqlite` 可保留无 cgo 构建，需核对驱动支持的架构、SQLite 特性和实际备份恢复 |
| 大文件与后台任务 | 流式处理大文件，CPU 任务放独立进程，避免大 Buffer 和长时间同步操作挤占 HTTP 响应 | Go 的流式 I/O、goroutine 和 `context` 适合编排并发和取消，仍需限制同跑的编译、转码和写入任务 |
| NAS 后台编译 | 可开独立进程沿用经验证的同版本 Node 运行时，编译依赖和媒体工具另行打包 | 主服务可独立运行，NAS 如使用相同 MindAR 编译器，则另带 Node CLI。若在浏览器编译，前端构建工具只需在开发和发布时运行 |
| 手机体验和媒体处理 | 共用浏览器 AR、导入路径与媒体工具。实际等待时间取决于手机、编译和转码链路 | 共用浏览器 AR、导入路径与媒体工具。主服务常驻差异和后台负载需用相同样本实测 |
| 多年维护 | 跟进 Node 安全版本与 npm 依赖。容器能固定依赖组合，升级时仍需更新镜像 | 宿主无需安装 Go runtime。修复 runtime、标准库和依赖时，需要用更新后的工具链重新出包 |

Node 官方即使提供 SEA，发布物也包含目标平台的 Node 二进制，原生模块仍需适配。Go 主程序的部署优势来自可选的无 cgo 组合与前端静态资源嵌入。两种方案继续使用按目标环境构建的 FFmpeg 等外部工具。[Node 平台文档](https://github.com/nodejs/node/blob/v26.x/BUILDING.md#platform-list)、[Node SEA](https://raw.githubusercontent.com/nodejs/node/v26.x/doc/api/single-executable-applications.md)、[Go cgo](https://pkg.go.dev/cmd/cgo)、[Go embed](https://pkg.go.dev/embed)、[Go SQLite 驱动](https://pkg.go.dev/modernc.org/sqlite)

### 迁移到其他 NAS 或普通 Linux

| 要迁移的能力 | 选型的实际影响 |
| --- | --- |
| 启动主服务 | 裸机或原生部署偏向 Go，少一项宿主运行时。若目的地都支持容器，两种语言都可固定运行环境并发布 amd64 和 arm64 变体。镜像中的 fnOS Socket、目录等配置仍要替换。[Docker 多平台构建](https://docs.docker.com/build/building/multi-platform/) |
| 恢复现有相册并扫码 | 两种语言都能读 SQLite。备份应包含一致的数据库快照、封面、视频和目标包，保留生成目标包的最终参考图与编译版本。应用库使用相对路径或素材 ID，恢复到新根目录后应能继续扫描原先打印的照片。[SQLite 跨平台文件格式](https://www.sqlite.org/onefile.html)、[SQLite 备份](https://www.sqlite.org/backup.html) |
| 登录与共享 | 权限绑定应用内成员 ID，fnOS UID 作为对应设备实例的外部账号绑定。换平台由管理员将新登录身份重新绑定到原成员，再核验个人与共享空间。fnOS 登录与 ACL 接入留在平台入口，应用内仍负责相册授权。[fnOS 统一网关](https://developer.fnnas.com/docs/core-concepts/gateway-registration/)、[文件 ACL](https://developer.fnnas.com/api/authorization/file-acl/) |
| 继续新增素材 | 普通 Linux 可经上传或管理员配置的导入目录取材。飞牛文件选择器及其 ACL 属于平台接入。直接引用原先的 NAS 源路径时，迁移需重连媒体与权限。将扫码必要素材复制到应用库更便于整库恢复，代价是占用额外空间 |

建议将 FPK 随包启动、统一网关登录、飞牛目录选择与 ACL 放在接入部分。两种部署可共用 HTTP 业务逻辑，飞牛入口使用网关验证身份，普通 Linux 入口使用适用于该部署的认证方式。普通 HTTP 入口从自己的可信认证来源取得身份，飞牛身份 Header 只在可信网关通道内使用。数据根目录、媒体工具路径和访问入口按部署配置。迁移目标可用第七节 V10 验证。

## 四 两份报告的共识与修正

| 议题 | Claude 观点 | Gemini 观点 | Codex 复核与处理 |
| --- | --- | --- | --- |
| 主服务排序 | A 优先，B 备选，维护者背景可改变排序 | A 优先，B 在资源或维护偏好下更优 | 按维护偏好、是否原生迁移和编译器运行位置选 A 或 B |
| 同版本 MindAR 编译 | 一处称只有 A 能同版本同锁文件编译，另处认可 CLI | B 可调用 Node CLI | 两种方案均可复用同一编译器，A 减少语言边界 |
| 去 canvas | 灰度像素适配作为推断与实验 | 定为必须剥离并直接喂灰度 | 原始编译入口仍依赖 Canvas API。升级或构建 canvas、实现像素适配器、保留浏览器编译都是待验证候选 |
| 单目标编译与合包 | 按目标编译、按相册合并 | 强调毫秒级合并 | 格式层面有依据。合包涉及解码、校验和编码，耗时、内存及目标顺序映射需实测 |
| 识别规模 | 认为成本随目标数增长 | 给出 100/500 张等风险推断 | 源码支持规模风险，但匹配是候选顺序搜索，可早停，连续跟踪时行为不同。安全容量需要设备测量 |
| NAS CPU 编译慢 | 会削弱 A 的优势 | 认为慢到阈值后 B 必然胜出 | 相同 Node 编译器的慢是共有成本。切回浏览器后重新比较主服务，不自动得出 B 胜出 |
| Go 维护与内存 | 给出经验量级和部署便利 | 强调 15–40 MB、五到十年免维护 | 去除未经测量的数值及免维护承诺。Go 也需更新 runtime、标准库和依赖并重新发布 |
| Node 生命周期 | 指出 Node 22 EOL，一处将风险列为 A 特有 | 主要关注 Node ABI 风险 | B 在 NAS 使用 Node CLI 时也应维护该运行时。随包固定版本有利复现，需要持续更新 |
| FFmpeg HEIC 基线 | 区分底层支持与 8.1 CLI 分块支持 | 建议 7.x+ CLI | 官方 Changelog 将 tiled HEIF CLI 支持列在 8.1。选择实际具备能力的构建或 libheif，并跑真实样本 |
| 原生与 Docker | 原生优先，记录容器适配成本 | 原生优先，对 Docker 限制表述较强 | 两种 FPK 都有官方路径。原生适配更直接是推荐依据，Docker 挂载、权限和网关可通过实验比较 |
| 飞牛相册流程 B | 主要建议授权备份目录 | 用备份目录作为降级路径 | 文件目录接入是可验证替代路径。PRD 的相册直接选取仍需单独核查并由用户接受入口调整 |

### 编译与规模的源码依据

MindAR 1.2.5 的 `CompilerBase` 经 Canvas 读取像素并生成灰度数据，导出带版本号的 `dataList`。合并独立目标在结构上可行，仍需校验二进制字段、尺寸、版本与 `targetIndex` 对业务记录的关系。`controller.worker.js` 遍历传入候选且可在命中时结束搜索。tracker 会为全部加载目标预建追踪张量，特征点张量填充至包内最大点数，并逐个目标预热；匹配早停仍需承担随加载集合增长的初始化成本。参考 [锁定编译源码](https://github.com/hiukim/mind-ar-js/blob/v1.2.5/src/image-target/compiler-base.js)、[匹配 worker](https://github.com/hiukim/mind-ar-js/blob/v1.2.5/src/image-target/controller.worker.js)、[tracker](https://github.com/hiukim/mind-ar-js/blob/v1.2.5/src/image-target/tracker/tracker.js)。

同一版本提供 Node 离线编译样例。`OfflineCompiler` 导入 `canvas` 并注册 CPU kernel，PoC 锁文件将 `canvas` 固定到 2.11.2，`.npmrc` 跳过安装脚本。给定灰度数据仍需适配原编译入口，从发行依赖移除 `canvas` 还需调整打包或维护 fork。[Node 样例](https://github.com/hiukim/mind-ar-js/blob/v1.2.5/examples/nodejs/createImageTargetLibrary.js)、[OfflineCompiler](https://github.com/hiukim/mind-ar-js/blob/v1.2.5/src/image-target/offline-compiler.js)

浏览器编译适合先验证少量登记，正式使用时可把单张产物持久化供后续扫描。批量导入或 NAS 目录导入如果要求确认上传后关掉页面也能完成，优先实测 NAS 独立进程。比较时用相同最终参考图、引擎版本和目标手机，记录单张和批次总耗时、峰值资源、页面离开后状态及打印件识别。编译放到 NAS 只改变登记流程，扫描时仍需按手机可承受的目标数下发授权目标包。首选按册验证容量，若要求跨册直接扫且加载容量不满足，再比较候选检索等方案。

### 运行时与媒体的核查依据

Node 官方计划列出 Node 22 的支持截止日为 2027-04-30，24 为 2028-04-30，26 为 2029-04-30。飞牛官方运行时页列举 `nodejs_v22`、`python312`、`java-21-openjdk` 作为示例，应用中心实际可安装版本待查。若选 Node，优先评估仍有较长维护期且能可靠安装的 LTS。`node:sqlite` 自 v22.13.0 可直接加载，在 v22 分支仍为 1.1，v24.15.0 起为 1.2（候选）。应按实际 Node 小版本、驱动和备份能力裁定。[Node 发布计划](https://raw.githubusercontent.com/nodejs/Release/main/schedule.json)、[Node 22 SQLite 文档](https://raw.githubusercontent.com/nodejs/node/v22.x/doc/api/sqlite.md)、[Node 24 SQLite 文档](https://raw.githubusercontent.com/nodejs/node/v24.x/doc/api/sqlite.md)、[飞牛运行时](https://developer.fnnas.com/docs/core-concepts/runtime/)

Go 官方支持最新两个主要版本，产品使用 Go 二进制仍需通过重新构建分发安全修复。[Go 支持政策](https://go.dev/doc/devel/release#policy)

FFmpeg 官方在 8.1 下列出 CLI 对分块 HEIF 的支持。建议用 FFmpeg / ffprobe 裁剪、抽帧、探测媒体和制作兼容播放版，用实际构建验证 HEIC 样本。需要单独的 HEIC 解码时再加带 HEVC 解码能力的 libheif。按真实样本检查方向、Display P3/HDR 到目标输出的颜色、非关键帧精确裁剪及手机音画播放。H.264/AAC MP4 可作为兼容派生件，对已验证可播的视频按需生成。普通视频裁剪的最长场景另选足够长的样本，现有 `IMG_0660.MOV` 约 27.987 秒。[FFmpeg Changelog](https://raw.githubusercontent.com/FFmpeg/FFmpeg/master/Changelog)、[libheif](https://github.com/strukturag/libheif)

canvas 2.11.2 的 Linux 预编译发行资产为 glibc-x64，3.2.3 列有 Linux x64 与 arm64 的 N-API 资产。使用旧版构建、新版兼容或去原生 canvas 适配，都需要锁定版本后验证。[2.11.2 资产](https://github.com/Automattic/node-canvas/releases/expanded_assets/v2.11.2)、[3.2.3 资产](https://github.com/Automattic/node-canvas/releases/expanded_assets/v3.2.3)

## 五 推荐职责划分

Go 主服务按以下职责划分。飞牛与普通 Linux 是同一业务服务的两种部署方向，各自提供经过验证的登录身份和素材访问范围。

```mermaid
flowchart TD
    mobile["手机管理与扫码页面<br/>TypeScript · MindAR · Three.js"] --> gateway["家用 HTTPS 入口与 fnOS 统一网关"]
    mobile -.-> standalone["普通 Linux HTTPS 与认证入口"]
    gateway --> service["Go 业务服务<br/>业务权限与任务编排"]
    standalone -.-> service
    service --> db[("SQLite 元数据候选")]
    service --> files[("配置的素材与映射目录")]
    service --> media["媒体工具进程<br/>FFmpeg / libheif 等"]
    media --> files
    service --> compile["NAS 编译候选<br/>锁定的 JS 工具"]
    compile --> files
    mobile -.-> browserCompile["已验证的浏览器编译路径"]
    browserCompile -.-> service
    service --> fnapi["fnOS 授权目录与 ACL API"]
    native["原生导入候选<br/>按 Live 资源验证结果决定"] -.-> gateway
    db -.-> backup["一致备份与恢复"]
    files -.-> backup
```

媒体处理和识别编译应与日常请求调度分开管理，并发由目标机器测量决定。任务需要支持取消、幂等、重启恢复和子进程退出。

## 六 部署、权限与数据管理

### 原生 FPK 与 Docker 型 FPK

两种形态都通过 `.fpk` 安装。官方统一网关支持将 `${TRIM_APPDEST}` 挂入容器并由应用创建 `app.sock`，两种形态均可复用飞牛会话上下文。[统一网关](https://developer.fnnas.com/docs/core-concepts/gateway-registration/)、[Docker 案例](https://developer.fnnas.com/docs/examples/docker/)

- **原生 FPK** 以包用户在宿主访问被授权路径，适合多个家庭成员在不同目录或存储池动态选取素材。需验证目标架构上的受支持运行时、SQLite 驱动和 FFmpeg/libheif 构建，安装时可能需要依赖应用。
- **Docker 型 FPK** 可将运行时与媒体库固定在镜像中，适合导入根目录固定、宿主依赖难以复现或已有成熟的 Docker 运维方式。容器用户、Socket、API token 和目录挂载需要联调。授权发生在已挂载根目录内时，可能沿用原挂载，根目录外则需要调整挂载或改变导入路径。升级或重装后的 token 传递和任务恢复以实机结果为准。[API 调用方式](https://developer.fnnas.com/api/calling/)、[Docker bind mounts](https://docs.docker.com/engine/storage/bind-mounts/)

### 同 NAS 多账号

统一网关提供可信的用户会话身份，包进程以应用账号运行。读取用户源目录前，需要结合当前用户、授权路径和 ACL；图片、视频、识别包与应用内共享关系也需要业务授权。包进程已能读取一条路径，不代表所有家人都可读取该内容。[统一网关](https://developer.fnnas.com/docs/core-concepts/gateway-registration/)、[授权概览](https://developer.fnnas.com/api/authorization/overview/)、[文件 ACL](https://developer.fnnas.com/api/authorization/file-acl/)

复制进应用专用素材库后，源文件移动或删除也能继续扫码，代价是新增存储用量。引用用户原目录可降低复制成本，播放时则需持续核对源文件位置和 NAS ACL。两种做法的共享及撤权行为需相应验证。

### 保存与备份

建议用 SQLite 保存记录、配对、相册、授权和持久化任务，媒体文件保存在配置目录。数据库文件放在 NAS 本机文件系统，采用 WAL 时保持写事务短小，避免将运行中的库放在 SMB/NFS 挂载上。在线备份或 `VACUUM INTO` 生成数据库快照后，备份同一批记录引用的原件或派生件并实际恢复校验。`.mind` 可以重建，应保留对应的最终参考图和编译版本。[SQLite WAL 文档](https://www.sqlite.org/wal.html)、[SQLite 备份机制](https://www.sqlite.org/backup.html)

“原片加裁剪入出点”可作为非破坏编辑候选。若共享权限只允许观看片段，需要保证媒体交付方式也符合该范围，单靠前端暂停不构成片段访问隔离。

### 手机 Live Photo 与飞牛相册

WebKit 上游 `WKFileUploadPanel.mm` 的 `PHPicker` 分支对每个选择结果取一个上传项，有视频表示时优先取视频，否则取一个图片表示。浏览器内多选文件可以交付若干文件，容器中实际包含的资源和编辑版本仍取决于选择入口。Safari 直选因此只能作为待实测的 A1 入口。[WebKit 选择器源码](https://github.com/WebKit/WebKit/blob/main/Source/WebKit/UIProcess/ios/forms/WKFileUploadPanel.mm#L1057)

| 导入方式 | 适用条件与仍需验证的结果 |
| --- | --- |
| 手机先存为视频，再选打印封面和视频 | 可作为少量制作的候选。苹果支持生成独立视频，封面仍需用户选定，有可靠标识则校验配对，否则显式确认每一对。快捷指令的产物同样按样本验证。[苹果存储为视频说明](https://support.apple.com/zh-cn/105029) |
| 先通过飞牛相册备份，再从获授权目录选取 | 适用于用户接受先同步。检查当前封面、配对视频和可用配对标识，尤其验证改过封面和裁剪后的素材。官方 API 当前公开的是文件授权与 ACL，已核查的官方范围内未见公开相册时间线、相簿和 Live Photo 资源选择接口。目录入口若要代替流程 B 的直接相册入口，需用户确认。[飞牛开放 API](https://developer.fnnas.com/api/overview/) |
| 轻量 Swift / PhotoKit 导入端 | 手机批量一选即导入如果是硬要求，优先验证这条路径。PhotoKit 可请求包含编辑的当前图像，并在资源存在时读取渲染后的配对视频。验证图库选择及授权、iCloud 按需下载、NAS 登录和重试，另需维护签名分发。扫码观看继续沿用 Web。[Apple 当前图像](https://developer.apple.com/documentation/photos/phimagerequestoptionsversion/current)、[当前配对视频](https://developer.apple.com/documentation/photos/phassetresourcetype/fullsizepairedvideo)、[iCloud 资源获取](https://developer.apple.com/documentation/photos/phassetresourcerequestoptions/isnetworkaccessallowed)、[TestFlight 分发](https://developer.apple.com/help/app-store-connect/test-a-beta-version/testflight-overview/) |

## 七 所有方案共有的可行性任务

| 编号 | 验证目标 | 核查内容及完成依据 | 决策影响 |
| --- | --- | --- | --- |
| V1 | 设备与运行时基线 | 记录 NAS CPU/架构、可用内存和系统版本。虚拟机记录实际 vCPU 与内存分配。同时核对飞牛 App 版本、Docker 和可安装运行时。官方文件授权与 ACL 页列出 fnOS ≥ 1.2.0401、飞牛 App ≥ 1.34.0。统一网关有独立版本条件 | 核对可用集成与依赖版本 |
| V2 | NAS 身份及媒体入口 | 两账号通过目标 FPK 核验网关身份、目录 ACL 与共享范围。分别从计划使用的 Safari 和飞牛 App 入口验收可信 HTTPS、后置相机、WebGL、大文件上传、视频 HTTP Range 和实际播放 | 确认手机和 NAS 集成方式，必要时比较原生包与容器 |
| V3 | Live Photo 完整导入 | 用未编辑、改过封面、改过封面并裁剪及仅 iCloud 保存原件的样本，对比 Safari、飞牛备份及候选原生入口获得的图片、视频、配对信息、批量等待与失败重试 | 决定是否增加原生导入入口或调整操作流程 |
| V4 | 飞牛相册流程 B | 分别确认官方相册选择能力与备份目录授权路径，列出其体验差异 | 用户接受替代入口后再细化方案 |
| V5 | 编译路径 | 用同一最终封面比较浏览器和 NAS 的编译产物识别，记录单张、批次、峰值资源及依赖构建。批量导入时核验关闭页面、恢复与重试 | 决定编译位置及其给主服务带来的运行依赖 |
| V6 | 多目标规模 | 选不同照片规模和相似内容，测启动、未命中搜索、目标位置、连续跟踪、温升和内存 | 决定按册加载或服务端检索的必要性 |
| V7 | 媒体工具 | 用实际 HEIC、HEVC、PCM/AAC 样本检验方向、色彩、时间戳、裁剪、抽帧和播放 | 确定可发布的媒体工具构建 |
| V8 | 可靠性与恢复 | 导入中断、重复登记、任务重启、分享撤回、备份恢复 | 确认数据和权限行为 |
| V9 | 实际资源占用 | 在正式 Go 服务上测空闲、扫码播放和转码或编译并行时的进程资源与响应 | 据实设置并发和资源预算 |
| V10 | 离开 fnOS 的恢复 | 在普通 Linux 用同一业务版本和新的数据根目录恢复小型相册。重新绑定两名成员，核对私人和共享记录权限、原打印件扫码播放、以及新素材导入。若目标 CPU 架构不同，另验该架构的主程序及媒体工具 | 验证相册数据和核心工作流可迁移 |

具体测试阈值由用户结合照片规模和可接受等待时间确认。原报告中的“编译少于 60 秒”和“识别 1.5 秒”均为待讨论假设。

方向讨论可以先收敛到主服务维护者、扫描和导入体验、素材库归属、SQLite 与媒体进程的职责。NAS 和手机实测决定可用入口、具体安装包与运行时、批量编译的位置、单次扫描的目标范围和可发布的媒体构建。优先核对 V1、V3、V4，对拟上线入口做 V2，随后用 V5–V7 落实体验和兼容性。

## 八 提请用户裁定

用户可以先确定方向和验证优先级，再根据实测冻结具体依赖。

| 裁定项 | 选项或待补信息 | 当前状态 |
| --- | --- | --- |
| 主服务与前端语言 | Go 主服务、TypeScript 网页端 | 2026-11-29 用户已裁定 |
| FPK 方式 | 现有 Docker 使用方式、导入目录是否跨账号和存储池动态选择 | 待用户裁定 |
| 扫描范围 | 可从本册进入扫一扫，或要求打开扫一扫直接识别全部已授权内容 | 待用户确认 |
| Live 导入体验 | 是否接受先备份，还是一期必须手机选一次即批量导入。少量手工导出作为单独的体验选择 | 待用户确认与验证 |
| 内容保存 | 源文件引用或复制，原片保留、裁剪结果及备份方式 | 待用户确认 |
| 验证先后 | 建议先 V1–V4，再验证编译、规模与媒体构建 | 待用户安排 |

后续裁定继续记录选择、成立前提、备选触发条件与已通过的验证项。

## 九 来源与复核方式

Claude 与 Gemini 原文保留在本目录，作为独立意见输入。它们的模型名称为作者自述的出处信息。2026-11-27 的复核读取了 PoC 锁文件、已安装的 MindAR 1.2.5 源码、Apple 和其他上游资料。WebKit 行为依据当日读取的 `main` 分支，目标手机仍待验证。2026-11-29 追加双候选对照，复核了 Go、Node、SQLite、Docker 和飞牛官方资料。NAS 安装、编译基准、手机测试与跨平台恢复均待后续验证。[飞牛开发者文档全文](https://developer.fnnas.com/llms-full.txt)
