# home-ar-photo 技术选型独立评估（Claude）

评估日期为 2026-11-27（Asia/Shanghai）。本报告只做资料核查、源码阅读和分析，没有修改已有代码、安装依赖或改动 NAS。最终技术选型由用户裁定。

证据标记说明：

- 【实测】项目验证记录中的实际执行结果（`docs/VALIDATION.md`、`docs/PHONE_PRINT_VALIDATION.md`）。
- 【官方】官方文档、官方仓库或官方发布信息。
- 【源码】当前锁定版本的依赖源码，或上游仓库当前源码。
- 【社区】社区帖子、第三方文章。只作线索，结论需实机验证。
- 【推断】本报告基于以上证据的推断，未经测量。

## 一 结论与前提

### 首选与备选

**首选：方案 A，TypeScript 前端 + TypeScript / Node.js 后端。** 部署为原生 FPK，经飞牛统一网关访问；元数据用 SQLite，素材放应用自管的数据共享目录；FFmpeg 与 exiftool 作为随包 CLI；MindAR 识别目标在 NAS 端独立 worker 中编译。

**备选：方案 B，TypeScript 前端 + Go 主服务 + Node 编译 CLI。** 适合更看重多年免运行时升级、低内存和跨架构发行的情形。

第三顺位取决于用户回答。维护者以 Java 为主并打算亲自维护后端时选 D；计划近期做服务端图像检索、相似去重等算法功能时选 C，或在 A/B 上加一个 Python 检索服务。

### 理由

1. **一期最难的四个问题与后端语言无关。** 换语言解决不了它们。
   - Safari 取不到实况照片的配对视频。WebKit 当前源码对选择器的每个结果只上传一个文件，有视频类型取视频，否则取第一个图片类型【源码】。
   - 飞牛开放 API 第一期只开放文件授权、ACL 检查、路径转换、页面路由和平台配置，**没有飞牛相册接口**【官方】。
   - 识别规模受 MindAR 结构限制。单目标 `.mind` 约 0.54 MB【实测】，每帧检测按目标逐个线性匹配，追踪器按目标预建 GPU 张量【源码】。
   - 手机相机需要可信 HTTPS 安全上下文，访问域名和证书决定扫一扫能否用。
2. **后端自身负载很轻。** 它的工作是鉴权、元数据读写、Range 发流、调用 FFmpeg 和调度任务，四种语言都能胜任。差异集中在三处：识别编译能否同进程复用、打包与运行时周期、维护者熟练度。
3. **A 的实际收益。**
   - 只有 A 能在 NAS 端用与浏览器同一版本、同一锁文件的 MindAR 编译，保证 `.mind` 格式（`CURRENT_VERSION = 2`）读写一致【源码】。
   - 前后端共用一套工具链和类型定义，现有单测和 Playwright 回归直接沿用。
   - 飞牛官方 Native 案例正是 Node.js + React + 统一网关 + `X-Trim-Userid`【官方】，接入路径最短。
   - MindAR 上游最后一次发布是 2024-01-16（v1.2.5），最后一次推送是 2024-06-11【官方】。长期使用大概率要自维护 fork。fork 是 JS，前端无论选哪种后端都要维护它，A 的后端也能共用。
4. **A 的这项优势只是中等且可逆，不是决定性的。**
   - Node 端的 `OfflineCompiler` 依赖原生 `canvas`。锁定的 canvas 2.11.2 只提供 linux-glibc-x64 预编译包，3.x 才有 linux-arm64【官方】。它还使用 tfjs 纯 JS CPU 后端，速度未测【源码】。
   - B、C、D 也能把同一段 JS 作为 CLI 工具调用，代价只是多一个运行时。
   - 因此 A 相对 B 的领先幅度有限，验证结果可能翻转顺序。
5. **A 有一个具体风险。** 飞牛运行时文档示例为 `nodejs_v22`【官方】，Node 22 于 2027-04-30 结束维护【官方】。需要确认 fnOS 是否提供 Node 24/26 LTS，否则随包携带 Node 运行时。

### 维持首选所需的前提

- **P1** 目标 NAS 系统版本不低于 `1.2.0401`、飞牛 App 不低于 `1.34.0`（开放 API 要求），统一网关要求国内版不低于 `1.1.3100`【官方】。同时能安装 Node LTS 运行时，或接受随包 Node。
- **P2** 一期不引入原生 npm 插件。SQLite 用内置 `node:sqlite`，图像与视频交给 CLI。
- **P3** 验证项 V7 证明 Node 端编译能在目标 NAS 上完成，且产物能被现有前端识别。若不成立，退回浏览器端编译，A 与 B 的差距缩小到维护者偏好。
- **P4** 后续开发以 AI 辅助为主，维护者能读写 TypeScript。

### 会改变推荐的新信息

| 新信息 | 推荐变化 |
| --- | --- |
| 维护者明确以 Java 为主，且要亲自维护后端 | D 升为首选候选。建议轻量化 JVM 配置，编译仍走 Node CLI 或浏览器 |
| NAS 是小内存 ARM 设备，或 fnOS 没有 Node LTS 运行时，或希望多年不跟进运行时 | B 升为首选 |
| 容量测试显示按相册加载不够用，需要服务端图像检索 | A/B 加 Python 检索服务；若检索和相似去重成为核心功能，C 作主服务也合理 |
| 飞牛相册备份不保留编辑后的封面，且用户不接受手工流程 | 增加 Swift 导入端。与后端语言无关，但多一个 Swift 维护面 |
| 家人有 Android 手机 | HEVC 转码需求上升。语言中立，但影响 NAS 硬件加速和 FPK 形态选择 |

**建议先执行 V1、V3、V4，再锁定语言。** 这三项只需设备操作，不写业务代码；V2 需要一个最小探针包。

## 二 需求与现状理解

### 已确认需求

- 家庭成员共用一台飞牛 NAS，各用独立飞牛账号。应用以 `.fpk` 安装。
- PRD 在本轮更新中把定位扩展为个人与家庭的长期生活影像记录，覆盖伴侣共同生活和孩子成长。照片规模和使用年限都会超出成长相册的初始设想，本报告按"多年、多相册、持续增长"评估。
- 素材来源有三类：手机本地素材、飞牛目录中的视频、流程 B 从飞牛相册直接选取。
- 实况照片使用用户在 iPhone 相册中调整后的封面，以及对应的动态资源。
- 普通视频可裁剪，上限暂定 1 分钟。封面可从片段截帧，也可另选图片。
- 素材保存到可配置的 NAS 目录，支持个人 AR 相册、共享文件夹和家人授权观看。
- 先保存后打印，打印后批量勾选已有记录登记，并做重复图片检查。
- 手机扫一扫后在照片平面播放内容。应用数据支持定期备份。
- 应用不设 AR 照片张数额度。可扫描的规模另由识别性能决定。

### 可复用原型

| 模块 | 当前能力 | 正式产品复用判断 |
| --- | --- | --- |
| `src/camera.js`、`src/ar-session.js` | 相机请求、取消、迟到授权、初始化失败释放；MindAR Controller 识别与跟踪 | 高。迁 TS 后保留生命周期修复。当前写死 `TARGET_INDEX = 0`、`maxTrack: 1`，需补多目标的目标序号到记录的映射 |
| `src/ar-view.js`、`src/video-texture.js`、`src/playback.js` | Three.js 视频平面、手动视频纹理更新、播放与暂停竞争处理 | 高。这些是已踩过坑的修复，升级 Three 或 MindAR 时必须重跑渲染测试 |
| `src/compiler.js` | 浏览器 Worker 编译，外层失败通道与 90 秒超时，图片缩到长边 1024 | 浏览器端作为降级路径保留。NAS 端需要另写不依赖 DOM 的入口 |
| `src/media.js` | 只接受 JPG、PNG、WebP，拒绝 HEIC；`fitVideo` 等比适配 | `fitVideo` 复用。格式校验改为服务端规范化后基本不再需要 |
| `src/main.js` | PoC 界面，含未提交的测试素材预载改动 | 低。正式界面重写，未提交改动本轮保留不动 |
| `tests/` | 15 项单测，7 项 Playwright（合成相机、真实 MindAR 匹配跟踪） | 高。作为回归基线 |
| 依赖 | MindAR 1.2.5、Three 0.160.1、tfjs 4.16.0、Vite 8.3.7、Playwright 1.65.0 | 以 `package-lock.json` 为准。`.npmrc` 的 `ignore-scripts=true` 跳过了 canvas 原生构建 |

### 证据边界

| 已有证据 | 尚未验证 |
| --- | --- |
| iPhone 12 Pro、iOS 26.3.1、Safari 扫屏识别 `IMG_0676` 并播放原配对 MOV，覆膜打印件可识别【实测，用户反馈】 | 手机直接选择实况照片后能否同时取得编辑后封面和配对视频 |
| `IMG_0660.MOV` 4.62 秒截图扫屏识别并播放原视频【实测，用户反馈】 | fnOS 安装、统一网关、飞牛 App 内嵌页面的相机与文件选择 |
| 桌面 Chrome 单目标编译约 12.8 秒，产物 537,749 字节（768×1024）【实测】 | iPhone 端编译耗时、NAS 端编译 |
| 引擎主包约 1.72 MB，gzip 约 445 KB【实测】 | 多目标规模、误识别率、长时间发热 |
| HEIC 与 MOV 的实况标识一致，可用于配对【实测，ImageIO / AVFoundation】 | 飞牛相册备份后的文件能否保留该标识与编辑结果 |

### 待补条件

- NAS 型号、CPU 架构（x86 或 ARM）、内存、fnOS 版本、飞牛 App 版本。fnOS ARM 版 2026-02-10 才发布公测【社区，媒体报道】，ARM 设备应单独验证。
- 家人手机的系统与型号。
- 外网与 HTTPS 访问方式：FN Connect、自有域名，还是只在家中局域网。
- 照片规模预期，包括每年新增张数、单本纸质相册张数和打印尺寸。
- 维护者对 TypeScript、Go、Python、Java 的熟练度。本机全局开发规约中有 Java 17 + Spring Boot 3 + MyBatis-Plus 服务约定，推测 Java 是日常工作语言；现有 PoC 为 JS；Go 与 Python 熟练度未知。这只是推测，需要用户确认。

## 三 候选方案对比

### 3.1 职责分配

四个方案的手机端相同：TypeScript + Vite，扫码页沿用 MindAR + Three.js 的浏览器识别与跟踪；管理页使用飞牛 JS SDK `@trimjs/web-app` 调用文件选择与授权。

| 职责 | A：TS / Node | B：Go | C：Python | D：Java |
| --- | --- | --- | --- | --- |
| NAS 业务服务 | Node.js（Fastify 或 Express）监听网关 Unix Socket | Go `net/http` 监听 Unix Socket，单个静态二进制 | FastAPI / Starlette + uvicorn `--uds` | Spring Boot（Tomcat `unixDomainSocketPath`）或 Javalin / Jetty 12 |
| 识别目标编译 | 同进程 `worker_threads` 或子进程，与前端共用 MindAR 锁定版本 | 调用随包 Node 编译 CLI，或保留浏览器端编译 | 同 B | 同 B |
| 媒体处理 | 随包 FFmpeg、exiftool CLI | 同左 | 同左，另有 pillow-heif、PyAV 等库可选 | 同左 |
| 运行时依赖 | `nodejs_v22` 或更新 LTS【官方运行时页】，或随包 Node | 无需运行时；编译 CLI 另需 Node | `python312` + Node | `java-21-openjdk` + Node |
| 数据库驱动 | `node:sqlite`（22.13 起无需开关，仍为实验 1.1；24 为候选 1.2）【官方】 | `modernc.org/sqlite` 纯 Go，可免 cgo 交叉编译 | 标准库 `sqlite3` | xerial `sqlite-jdbc`（内置多平台原生库） |

### 3.2 统一维度对比

"共有"指四个方案相同的结论。

| 维度 | A：TS / Node | B：Go | C：Python | D：Java |
| --- | --- | --- | --- | --- |
| **1 功能覆盖与开发维护成本** | 前后端同语言，类型共享；PoC 模块直接迁 TS；编译可同进程；一套 npm 工具链。代价是 Node 版本跟进和 npm 依赖面 | 新增 Go 工具链；后端代码量相近；需维护 Node 编译 CLI 与第二个锁文件；接口类型靠 OpenAPI 生成同步 | 新增 Python；图像与元数据库最丰富；同样需要 Node CLI；依赖要按架构准备 wheel | 若维护者熟悉 Java，最易亲自维护；Spring Boot 对单台家用 NAS 偏重；同样需要 Node CLI |
| **2 fnOS 打包与运行** | 官方 Native 案例即此形态【官方】；Node 22 于 2027-04-30 EOL【官方】；纯 JS 依赖可跨架构，随包 FFmpeg 使安装包需分 x86 / arm | 交叉编译最简单，无运行时周期耦合；若编译放 NAS，仍依赖 Node | `python312` 运行时【官方】；`pip install` 依赖 NAS 联网，否则需随包按架构的 wheel；Python 3.12 于 2028-10 EOL【官方】 | `java-21-openjdk` 运行时【官方】；jar 本身跨架构；Temurin 21 支持到 2029-12-31【官方，经 endoflife.date 汇总】；启动慢、内存大 |
| **3 身份与文件权限** | 共有：信任网关转发的 `X-Trim-Userid` 等 Header；经 `/var/run/trim_open_gateway_apiscope.socket` 调开放 API。Node 内置 Unix Socket 客户端和服务端 | Go 标准库原生支持 | uvicorn 支持 `--uds`；客户端用 httpx 的 UDS transport | Tomcat NIO 支持 `unixDomainSocketPath`（JDK 16+）【官方】，Spring Boot 需定制；JDK 自带 HttpClient 不支持 Unix Socket，需第三方客户端【推断，需原型确认】 |
| **4 手机体验** | 共有：Safari 网页 AR 已验证；Safari 和飞牛 App 内嵌 WebView 都取不到实况配对视频【源码】；App 内相机权限未知 | 共有 | 共有 | 共有 |
| **5 飞牛素材集成** | 共有：无相册公开 API【官方】；只能经 `pickUserFile` / `pickSharedFile` 授权目录，再读文件；实况配对靠 ContentIdentifier（exiftool / ffprobe 读取） | 共有 | 共有；Python 的 EXIF 库更多，但 Apple MakerNote 仍建议走 exiftool | 共有；有较成熟的 Java EXIF 库，同样建议 exiftool 兜底 |
| **6 媒体处理** | 共有：FFmpeg 承担裁剪、截帧、HEVC 与 HDR 色调映射；iPhone 分块 HEIC 需 FFmpeg ≥ 8.1 CLI 或 libheif【官方】。sharp 预编译包不含 HEIC【官方】 | 共有；原生库需 cgo，建议纯 CLI | 共有；pillow-heif 可解码 HEIC，PyAV 可做精确截帧 | 共有；以 CLI 为主 |
| **7 识别编译与规模** | 同进程编译，与浏览器同一 MindAR 版本；需去掉 canvas 依赖并测 CPU 后端速度。规模策略各方案相同 | Node CLI 编译，效果同 A；也可只用浏览器编译 | 同 B；若后续做服务端检索，Python 生态最强 | 同 B |
| **8 后台任务与可靠性** | 共有：可靠性主要来自 SQLite 持久化任务表、幂等步骤和并发上限。Node 需把 CPU 任务移出事件循环；断点续传有官方 `@tus/server`【官方】 | goroutine 与子进程管理自然；`tusd` 是 tus 协议官方参考实现【官方】 | asyncio + 子进程可胜任；tus 服务端生态较弱【推断】 | 线程池成熟；tus 服务端为社区实现【推断】 |
| **9 存储与备份** | 共有：SQLite WAL + 内容寻址素材 + 每条记录的 sidecar JSON；备份内容与恢复流程与语言无关 | 共有 | 共有 | 共有 |
| **10 运行开销与长期维护** | 常驻内存中等【推断】；安装包小，运行时由 fnOS 依赖应用提供；需跟进 Node LTS | 常驻内存最低、安装最小【推断】；多年后仍可运行，只需重新编译修补 | 常驻内存中等，引入 numpy / OpenCV 后安装体积明显增大【推断】 | 常驻内存最高，可调优但仍最重【推断】 |

对第 10 维，同一工作负载下的分项判断如下。全部为推断，V9 可在目标 NAS 上实测。

| 工作负载 | 主要消耗方 | 语言差异 |
| --- | --- | --- |
| 日常扫码 | 手机端 MindAR 与视频解码；NAS 只发静态资源、目标包和视频 Range | 几乎没有。JVM 的常驻内存是唯一明显差别 |
| 批量导入 | 上传 I/O、哈希、exiftool / ffprobe 元数据读取 | 很小，主要受磁盘与网络影响 |
| 目标编译 | MindAR JS 编译（CPU 密集） | A 同进程，B/C/D 走同一段 JS 的 CLI，计算量相同 |
| 视频处理 | FFmpeg | 无。是否启用硬件加速取决于 `join-groups` 的 `video` / `render` 组和设备【官方】 |
| 备份恢复 | 文件复制、SQLite 快照 | 无 |

经验量级仅供排序，不作为结论：常驻内存 Go 约数十 MB 以内，Node 与 Python 约 50–100 MB，Spring Boot 默认约 150–300 MB。安装体积方面，Go 二进制约 15–30 MB；Node、Python、Java 的运行时作为 fnOS 依赖应用另行安装。FFmpeg 静态包每架构约 80–130 MB，四个方案都要带。

### 3.3 原生 FPK 与 Docker 型 FPK

**结论：一期采用原生 FPK。** 本产品高度依赖飞牛身份、文件授权和开放 API，这三项在原生进程中最直接。Docker 留给将来可能出现的重依赖服务，例如 Python 检索或机器学习。

| 关注点 | 原生 FPK | Docker 型 FPK |
| --- | --- | --- |
| 统一网关 | 服务监听 `${TRIM_APPDEST}/app.sock`【官方】 | 可行，需把 `${TRIM_APPDEST}` 挂进容器，由容器内服务创建 Socket【官方】 |
| 运行身份与 ACL | `run-as: package` 的应用用户获得授权目录 ACL【官方】 | 文档说明 `config/privilege` 不决定容器内进程身份【官方】。容器内 UID 与 Windows ACL 的关系需验证 |
| 运行时新增授权目录 | `pickUserFile` 授权后，原生进程立即可访问 | 容器挂载在创建时确定。新授权目录不会自动出现在容器里，除非挂载 `/vol1` 这类大范围路径，与最小权限冲突【推断】 |
| 开放 API | 进程直接读 `TRIM_API_TOKEN`，文档要求每次从当前环境读取，不要持久化【官方】 | 需把 Socket 挂进容器、把 token 传入环境。token 轮换后可能要重建容器【推断】 |
| 依赖可复现 | 需自行准备每个架构的 FFmpeg 等二进制 | 镜像固定全部依赖，buildx 多架构构建成熟 |
| 安装与网络 | 不依赖镜像仓库 | 依赖镜像拉取与 Docker 应用；镜像需支持目标架构【官方】 |
| 体积与资源 | 小 | 镜像通常数百 MB，另有 Docker 守护进程开销 |

### 3.4 数据库、前端与部署建议

- **数据库：SQLite（WAL）。** 单台家用 NAS 的写入并发很低，SQLite 免依赖应用、免运维，备份就是一个文件快照（`VACUUM INTO`）。不建议一期依赖 PostgreSQL 或 MySQL 依赖应用。
- **素材组织：内容寻址 + sidecar。** 原始素材按 SHA-256 存放，每条 AR 记录写一份 `record.json`，内容包括参考图、动态内容、裁剪入出点、归属、相册与授权。数据库可由 sidecar 重建，多年后换应用也能迁移。`.mind` 目标包是派生数据，可以重建。
- **前端：扫码页与管理页分开。** 扫码页保持原生 TS + Three.js，不引入框架，控制首屏体积；管理页用 React 或 Vue，按维护者熟悉度选择。飞牛官方案例使用 React【官方】，但这不构成约束。可加 PWA manifest 作为主屏幕入口，需单独验证 PRD 记录的 P11 项。
- **部署：只走统一网关。** 不声明 `service_port`，避免暴露未经飞牛登录校验的端口。使用 JS SDK 时在 manifest 声明 `micro_app=true`，并只声明实际使用的 `api-scope`【官方】。随包 FFmpeg 时分别发布 `platform=x86` 和 `platform=arm` 两个包。升级迁移写成幂等，卸载向导让用户选择是否保留数据【官方】。

## 四 推荐方案职责图

```mermaid
flowchart LR
  phone["iPhone Safari 或主屏幕 Web App<br/>MindAR 识别跟踪 + Three.js 播放"]
  ios["可选 Swift 导入端<br/>PhotoKit 取编辑后封面与配对视频"]
  gw["fnOS 统一网关<br/>校验登录态，转发 X-Trim-* Header"]
  svc["Node.js 业务服务<br/>API、业务授权、持久化任务队列"]
  worker["MindAR 编译 worker"]
  cli["随包 FFmpeg / exiftool"]
  db[("SQLite<br/>记录、相册、授权、任务")]
  lib[("应用数据共享目录<br/>素材、参考图、目标包、sidecar")]
  api["fnOS 开放 API<br/>授权目录查询、checkUserACL"]
  src[("用户授权目录<br/>飞牛相册备份文件、视频")]
  bk[("备份目标")]

  phone -- "HTTPS 访问域名 /app/home-ar-photo" --> gw
  ios -. "触发条件满足时" .-> gw
  gw -- "Unix Socket" --> svc
  svc --> db
  svc --> lib
  svc --> worker
  svc --> cli
  svc -- "Unix Socket + TRIM_API_TOKEN" --> api
  svc -. "按当前用户 ACL 只读导入" .-> src
  lib -. "定期快照" .-> bk
  db -. "定期快照" .-> bk
```

### 身份与存储权限模型

1. **身份。** 只信任网关转发的 `X-Trim-Userid`、`X-Trim-Username`、`X-Trim-Isadmin`。网关只确认已登录，业务授权由应用负责【官方】。管理员身份用于存储与备份配置。
2. **运行账号与登录用户。** 服务以专用应用用户运行。用户授权目录后，系统把 ACL 授予应用用户。官方文档明确要求：拿到授权路径不代表可以绕过当前用户的权限，返回内容前要用当前用户 `uid` 调 `trim.file.checkUserACL`【官方】。
3. **导入。** 从用户目录读取素材前先检查当前用户 ACL。推荐导入时复制到应用库，避免源文件移动或删除后映射失效；"引用模式"可作为后续选项。复制还是引用由 PRD 第七节待定，需用户裁定。
4. **个人与共享。** 推荐 AR 素材进入应用自管库，按 `owner_uid` 分子目录，共享由应用内授权表控制。若要求个人内容放进各成员自己的飞牛目录，那么向家人共享时，按官方指引家人也需要对该路径有 NAS 读权限，应用不应代为放行。这会改变共享的实现方式，需要用户裁定。
5. **识别数据同级授权。** `.mind` 除特征点外，还包含短边 256 px 与 128 px 的灰度图像数据【源码：`image-list.js` 与 `tracker/extract-utils.js`】，能看出照片内容。目标包必须与照片按相同权限下发，只给有权观看的用户。

### 任务流

上传或导入、哈希与去重、元数据读取与实况配对、生成参考图、编译目标、合并相册目标包，每一步都是持久化任务表中的一步。每步幂等、可重试，CPU 密集任务并发为 1。服务重启后从任务表恢复。语言对可靠性的影响小于这套设计本身。

## 五 关键依赖与可行性缺口

### 5.1 缺口清单

| 缺口 | 范围 | 证据 | 换语言能否解决 |
| --- | --- | --- | --- |
| Safari 选择实况照片只得到一个文件，没有配对视频 | 共有 | WebKit `WKFileUploadPanel.mm`（main@d0f9fb7）的 `_uploadItemFromResult` 对每个结果只取视频或第一个图片表示；默认 Compatible 模式会转码【源码】 | 否。需要飞牛相册备份路径或 Swift 导入端 |
| 编辑后封面的取得 | 共有 | `fullSizePhoto` 是修改后版本，`photo` 是原始版本；`fullSizePairedVideo` 是编辑后实况的当前渲染视频【官方】。飞牛备份取哪个版本未知 | 否 |
| 飞牛相册没有公开 API | 共有 | 开放 API 清单只有文件授权、ACL、路径转换、路由、平台配置【官方】。检索中出现基于逆向的第三方相册客户端，仓库当前已无法访问，不作依据 | 否。只能做文件级接入：授权相册备份目录，自行配对和生成缩略图 |
| 飞牛实况备份的文件形态 | 共有 | 社区与官方回复显示备份为 HEIC + MOV 两个文件，由飞牛数据库关联；开启"按拍摄日期重命名"后前缀为 `IMG_` / `VID_`，时间可能差 1 秒；存在实况倒置的已知问题【社区，fnOS 1.1.8 / App 1.26.1，2026-01】 | 否。配对应使用 ContentIdentifier，方向需单独校验 |
| 相机需要安全上下文 | 共有 | 浏览器只在安全上下文开放 `getUserMedia`【官方，MDN】。FN Connect 为 FN ID 子域名提供 HTTPS【社区】 | 否 |
| 飞牛 App 内嵌页面的相机与文件选择 | 共有 | JS SDK 区分 `isWeb`、`isStandaloneWeb`，移动端 App 内嵌页面不支持 `$on`【官方】；相机授权行为无文档 | 否，需实机验证 |
| 网关对大文件上传、长请求、Range 的限制 | 共有 | 文档未写明 | 否，需探针验证 |
| 识别规模 | 共有 | 逐帧线性匹配与按目标预建张量【源码】；单目标约 0.54 MB【实测】；ARKit 也建议检测图约 100 张以内【官方】 | 否。服务端检索阶段 Python 生态更有优势 |
| MindAR 上游停更 | 共有，主要影响前端 | 最后发布 2024-01-16，最后推送 2024-06-11，开放 issue 与 PR 合计 112 个【官方】 | 否。A 的后端可共用 fork |
| NAS 端编译的原生依赖 | A 内嵌；B/C/D 需 Node CLI | `offline-compiler.js` 依赖 `canvas` 并注册 CPU kernel【源码】；canvas 2.11.2 无 linux-arm64 预编译，3.x 有【官方】；可改为直接喂灰度像素，绕开 canvas【推断】 | 换语言不减少这项成本，反而多一个运行时 |
| HEIC、HDR、方向 | 共有 | FFmpeg 7.0 起 libavformat 支持 HEIF 静态图，8.1 起 CLI 支持分块 HEIF，最新稳定版 9.1 于 2026-11-20 发布【官方】；sharp 预编译包不含 HEIC【官方】 | 否 |
| Node 22 运行时生命周期 | A 特有；B/C/D 的 Node CLI 可固定随包版本 | Node 22 于 2027-04-30 EOL，24 到 2028-04-30，26 到 2029-04-30【官方】 | 换 Go 可消除 |
| Unix Socket 监听与调用 | D 有轻微摩擦 | Tomcat 支持 `unixDomainSocketPath`【官方】；需 Spring Boot 定制和第三方 UDS 客户端 | 可解决 |
| 依赖按架构安装 | C 特有 | `pip install` 需联网或随包 wheel【官方运行时页示例】 | 可解决，增加构建复杂度 |
| Docker 动态授权路径 | Docker 型 FPK 特有 | 见 3.3 | 改用原生 FPK |

### 5.2 实况照片导入路径与 Swift 导入端

可选路径从轻到重排列如下。

1. **飞牛相册备份后从 NAS 选。** 手机端只用飞牛官方备份，应用经目录授权读取 HEIC + MOV，用 ContentIdentifier 配对。无需自研 App；前提是备份保留编辑后封面（V4）。
2. **Safari 选静态图 + NAS 上找配对视频。** Safari 给出编辑后的静态图（需 V3 确认是否为编辑后版本），服务端用感知哈希在飞牛备份中找到同一实况，再取其 MOV。可行性取决于 V3 与 V4，实现较复杂。
3. **手工"存储为视频"。** 用户在 iPhone 照片中把实况存为视频，再在网页里分别选静态图和视频，应用自动配对。可用，但违背"批量导入"的体验目标。
4. **Swift 导入端。** 用 `PHPickerViewController` 取得资源标识，再用 `PHAssetResource` 导出 `fullSizePhoto`（无编辑时取 `photo`）和 `fullSizePairedVideo`（无编辑时取 `pairedVideo`）【官方】，上传到 NAS。

**Swift 导入端的触发条件**：V3 确认 Safari 取不到配对视频，**并且** V4 确认飞牛备份不能提供编辑后封面或可靠配对，**并且**用户不接受路径 3。

**必要范围**：只做"选实况、导出两份资源、带配对标识上传"。识别、播放、管理仍走现有网页 AR，不在原生端重做 AR。

**代价**：需要 Apple Developer Program 会员才能长期分发（TestFlight 或 Ad Hoc），免费签名有效期短；还需解决原生 App 的认证。网关校验的是浏览器会话。可选方案有两种：在 App 内嵌 WebView 登录飞牛，或由网页端签发短时一次性上传令牌，App 凭令牌上传。后者是否需要网关之外的入口需 V12 验证。

**另一条原生路线不建议一期采用。** ARKit 可在运行时用图片直接创建 `ARReferenceImage`，免去 MindAR 编译，跟踪也更稳。但检测集合建议约 100 张以内，最多同时跟踪 4 张【官方】，且整个扫码端要重写为原生 App。只有当 MindAR 在实体照片上的稳定性成为主要矛盾时才值得考虑。

### 5.3 识别规模策略

"应用无张数额度"和"一次能加载多少目标"要分开评价。前者是存储与数据模型问题，任何方案都能做到。后者受手机端识别引擎限制：按 0.54 MB 线性推算，100 个目标的包约 54 MB【推断】，且每帧检测的匹配成本随目标数增长【源码】。

建议分三层，按需启用。

1. **按单个目标编译，按相册合并。** `.mind` 是 msgpack 编码的 `dataList`【源码】，合并多个单目标数据不必重新编译，任何语言都能做。扫描时先选相册或纸质册子，只加载该册目标。上限 N 由 V6 测出。
2. **照片白边上的标记。** PRD 第七节已把"白边、标记"列为待定。若在白边印小二维码或编号，扫码先读标记，再只加载对应目标，规模可以无限增长。代价是影响观感，需要用户裁定。
3. **服务端检索，本地跟踪。** 未跟踪时上传一帧，NAS 返回候选目标，手机只加载候选目标包。这是商业云识别的常见形态，适合规模很大且不愿选册的场景。检索算法（局部特征词袋或全局描述子）在 Python 生态最成熟，这也是 C 或 Python 检索服务的触发条件。

### 5.4 媒体处理要点

- **非破坏裁剪优先。** 保留原片，记录入出点，播放时控制 `currentTime` 与暂停或循环，完全免转码。需要独立文件时再导出：流复制最快，但只能切在关键帧；精确裁剪需要重编码。
- **截帧在浏览器完成。** 用户在手机上选帧，前端画到 canvas 得到封面，所见即所得。服务端截帧要处理 HDR（HLG / Dolby Vision）的色调映射，否则颜色发灰。
- **HEIC 解码。** 用 FFmpeg ≥ 8.1 或 libheif CLI，并校验旋转与镜像变换。参考图与打印封面必须是同一张最终图。
- **播放兼容。** iPhone 播放 HEVC MOV 已验证【实测】。若家中有 Android，需要转码 H.264，NAS 是否有硬件加速和 `render` 组权限变得重要。
- **去重。** 先按原始字节 SHA-256 做精确去重。同一照片经 Safari 转码 JPEG 和 NAS 上的 HEIC 字节不同，需再用解码像素的感知哈希标记"疑似重复"，交给用户确认。有 ContentIdentifier 时把它作为实况的强标识。

## 六 最小验证清单

执行顺序由用户决定。建议 V1 → V3 → V4 → V2 → V6 → V7，其余按需执行。

**V1 NAS 基线**
- 目标：确认运行条件与可用运行时。
- 环境：目标 NAS，管理员账号。
- 步骤：记录型号、CPU 架构、内存、fnOS 版本、飞牛 App 版本；在应用中心查看可安装的 Node、Python、Java 运行时版本；确认 Docker 状态。
- 通过：系统不低于 `1.2.0401`，App 不低于 `1.34.0`；得到运行时清单，确认是否有 Node 24 或 26。

**V2 统一网关探针 FPK（原生）**
- 目标：确认身份、HTTPS 相机、大文件与 Range、开放 API。
- 环境：目标 NAS，两个家庭账号，iPhone Safari，飞牛 App，FN Connect 或自有 HTTPS 域名。
- 步骤：安装最小原生包（静态页、`/whoami` 回显 `X-Trim-*`、视频 Range、分别上传 200 MB 和 500 MB 文件、调用一次 `checkUserACL`）；分别从桌面浏览器、Safari、飞牛 App 打开，并在页面中请求相机。
- 通过：两个账号得到不同 `uid`；Safari 能拉起相机；Range 返回 206；大文件不被截断或超时；记录 App 内相机与文件选择的实际结果。

**V3 Safari 选择实况照片（P12 扩展）**
- 目标：确认网页能拿到什么。
- 环境：iPhone Safari，现有 PoC 页面或任意 `<input type=file>` 页面。
- 步骤：选择一张改过封面的实况照片，记录文件数量、MIME 类型、尺寸，以及静态图是否为改后的封面帧。
- 通过：得出明确结论。依据源码，预期只有一个静态图文件。

**V4 飞牛相册实况备份**
- 目标：判断能否不做 Swift 导入端。
- 环境：iPhone + 飞牛 App 相册备份（开启实况），目标 NAS。
- 步骤：备份 3 张实况照片：未编辑、改过封面、加过滤镜或裁剪；在 NAS 上检查 HEIC 与 MOV 是否都在、是否为编辑后版本、两者 ContentIdentifier 是否一致、命名规则和方向。
- 通过：能用 ContentIdentifier 配对，且静态图是用户最终封面。满足即可走路径 1，Swift 暂缓。

**V5 相册目录授权**
- 目标：确认流程 B 的文件级接入可行。
- 环境：V2 探针包。
- 步骤：用 `pickUserFile` 授权飞牛相册备份所在目录，读取文件并对另一账号调用 `checkUserACL`。
- 通过：本人可读；未授权账号返回不可读；路径转换显示可理解的路径。

**V6 识别容量**
- 目标：得到每册目标上限 N。
- 环境：iPhone 12 Pro Safari；真实家庭照片 20、50、100、200 张；打印件或屏幕。
- 步骤：逐张编译后合并成包；记录包大小、加载加预热耗时、首次识别耗时、相似照片误识别、帧率，以及连续 10 分钟的发热与降频。
- 通过：阈值由用户确定，建议加载 < 5 秒、识别 < 2 秒、误识别为 0；得出 N。

**V7 NAS 端编译**
- 目标：验证 A 的核心收益是否成立。
- 环境：目标 NAS，Node 运行时，不安装 canvas。
- 步骤：用直接喂灰度像素的方式调用 MindAR 编译 10 张图；把产物交给现有前端识别，做同图正样本与空白负样本。
- 通过：单张耗时与内存可接受（建议 < 60 秒），产物识别结果与浏览器编译一致。不通过时退回浏览器端编译，并重新比较 A 与 B。

**V8 FFmpeg 平台验证**
- 目标：确认媒体工具链。
- 环境：目标架构上的随包静态 FFmpeg（≥ 8.1）。
- 步骤：iPhone HEIC 转 JPEG（方向、色彩）；HDR HEVC 截帧色调映射；流复制裁剪与精确裁剪对比；1 分钟 4K 片段的耗时与 CPU 占用。
- 通过：输出正确，耗时可接受；并记录是否需要硬件加速。

**V9 运行开销对照（可选）**
- 目标：在 A、B、D 之间犹豫时提供实测依据。
- 环境：目标 NAS。
- 步骤：用各语言实现同一最小服务（网关 Socket、列表 API、Range），测常驻内存、启动时间和安装体积。
- 通过：得到同负载下的实测表，替代本报告第 3.2 节的推断值。

**V10 备份恢复演练**
- 目标：确认可恢复、可迁移。
- 环境：测试数据，另一存储位置。
- 步骤：SQLite 快照加素材目录备份，卸载后重装并恢复，再用 sidecar 重建数据库。
- 通过：扫描播放正常，授权关系一致。

**V11 Docker 对照（仅在考虑 Docker 型 FPK 时）**
- 目标：确认 3.3 节中的推断。
- 步骤：运行时新增授权目录后，容器内能否访问；token 轮换后能否继续调用开放 API；容器写入文件的 ACL。
- 通过：三项都无需重建容器或扩大挂载范围。

**V12 Swift 导入端可行性（仅在 V4 不通过时）**
- 目标：确认原生导入与认证方式。
- 环境：最小 iOS 工程，V2 探针包。
- 步骤：PHPicker 选实况照片，导出 `fullSizePhoto` 与 `fullSizePairedVideo`，上传到探针；分别尝试 WebView 会话和网页签发的一次性令牌。
- 通过：两份资源完整、配对正确，且有一种认证方式无需暴露未授权端口。

## 七 对其他方案的反向检查

### Codex 先前 Node.js 建议的弱点

1. **"复用 MindAR 编译"被高估。** Node 端编译要么构建原生 canvas，要么写像素适配层，还要接受 tfjs 纯 JS CPU 后端的速度。其他语言把同一段 JS 当 CLI 用也能得到同样产物。
2. **若保留浏览器端编译，A 的独有收益只剩"单语言"。** 当前已验证的编译路径恰恰在浏览器。
3. **运行时周期。** 飞牛文档只给出 `nodejs_v22`，五个月后 EOL。家庭影像应用要运行很多年，这一点比开发效率更重要。
4. **npm 依赖面与原生插件。** 依赖链长；一旦引入 better-sqlite3、sharp 这类原生插件，就要按架构构建。
5. **"类型共享"的收益在 AI 辅助开发下变小。** 任何语言都能用 OpenAPI 生成前端类型。
6. **语言优势不触及真正的难点。** Node 建议对实况导入、相册接入、规模、HTTPS 这些语言无关的问题没有帮助。

### 我自己结论的弱点

单语言、编译同进程和官方案例这三条理由都只是"顺手"，不是"必须"。若 V7 失败，或维护者明确偏好 Go 或 Java，A 的领先就不成立。

### 其他候选在什么条件下更优

- **B（Go）。** 多年免运行时维护最省心：二进制不依赖 fnOS 运行时版本，交叉编译 x86 / arm 最简单，常驻内存最低，`tusd` 是断点续传的官方参考实现。若 NAS 是小内存 ARM 盒子、fnOS 没有 Node LTS，或维护者愿意学 Go，B 应升为首选。代价是编译放 NAS 时同时维护 Go 与 Node 两套工具链。
- **C（Python）。** 当服务端图像检索、相似连拍去重、人物或场景识别进入近期规划时，Python 生态（OpenCV、pillow-heif、imagehash、PyAV、ONNX Runtime）显著领先。参考 Immich：服务端用 Node.js（TypeScript），机器学习服务用 Python（FastAPI），移动端用原生框架【官方】，与本报告"A 主服务 + 按需 Python 服务 + 按需原生导入端"的演进路线一致。代价是按架构准备 wheel、依赖体积，以及仍需 Node 编译。
- **D（Java）。** 若维护者日常写 Java，并希望不依赖 AI 也能自己读懂、调试后端，D 的可维护性优势是真实的。Temurin 21 支持到 2029 年底，也优于 Node 22。代价是 JVM 常驻内存、启动时间、Unix Socket 定制和 Node 编译。建议选 D 时采用轻量配置：限制堆、使用 Javalin 或精简的 Spring Boot，不引入完整企业级组件。

## 八 需要用户裁定的事项

1. **后端由谁长期维护，熟悉哪种语言？** 这决定 A、B、D 的排序。
2. **家人手机是否都是 iPhone？是否接受自研 iOS 导入 App？** 后者需要 Apple 开发者会员。
3. **实况导入首选哪条路径？** 先开飞牛相册实况备份、再从 NAS 选（无需 App），还是必须在手机上直接选。
4. **个人 AR 内容放在应用自管库（推荐），还是各成员自己的飞牛目录？** 后者会限制共享方式。
5. **扫描前先选相册或册子，或在照片白边加标记，可以接受哪一种？** 这决定识别规模策略。
6. **视频裁剪是否接受"保留原片 + 入出点"的非破坏方式？** 以及是否需要外网访问；外网访问时选 FN Connect 还是自有域名。

## 九 资料与出处

- 评估日期：2026-11-27。
- 评估模型：Claude Opus 5.5（`claude-opus-5-5`），运行于 Claude Code。模型信息只作出处记录。
- 项目基线：分支 `feat/local-photo-video-poc`，提交 `23c6480`，工作区含未提交的 `docs/VALIDATION.md`、`src/main.js` 改动及未跟踪的 PRD 等文件，本轮均未改动。PRD 在评估过程中有更新，本报告依据 17:59 的版本。

### 项目内资料

- `docs/PRD.md`、`docs/technical-selection/REVIEW_BRIEF.md`、`README.md`、`docs/HANDOFF.md`、`docs/DEVELOPMENT_NOTES.md`、`docs/VALIDATION.md`、`docs/PHONE_PRINT_VALIDATION.md`、`docs/validation-evidence.json`。
- `package.json`、`package-lock.json`、`.npmrc`、`vite.config.js`。
- `src/compiler.js`、`src/ar-session.js`、`src/ar-view.js`、`src/engine.js`、`src/media.js`。
- 锁定依赖源码：`node_modules/mind-ar/src/image-target/` 下的 `offline-compiler.js`、`compiler-base.js`、`controller.js`、`controller.worker.js`、`tracker/tracker.js`、`tracker/extract-utils.js`、`image-list.js`（mind-ar 1.2.5）。

### 飞牛（llms-full.txt 快照于 2026-11-27 获取；文档更新日志最新为 2026-11-19，fnpack 1.3.3）

- 应用框架、Manifest、环境变量、应用权限、应用资源、应用入口、index.cgi、统一网关、运行时：<https://developer.fnnas.com/docs/core-concepts/framework/>、<https://developer.fnnas.com/docs/core-concepts/gateway-registration/>、<https://developer.fnnas.com/docs/core-concepts/runtime/>
- Native 与 Docker 案例：<https://developer.fnnas.com/docs/examples/native/>、<https://developer.fnnas.com/docs/examples/docker/>
- 开放 API（2026-07-31 新增，要求系统 `1.2.0401`、App `1.34.0`）：<https://developer.fnnas.com/api/overview/>、<https://developer.fnnas.com/api/calling>、<https://developer.fnnas.com/api/authorization/user-access>、<https://developer.fnnas.com/api/authorization/file-acl>
- 完整文档：<https://developer.fnnas.com/llms-full.txt>
- 社区：实况备份文件形态与命名（fnOS 1.1.8 / App 1.26.1，2026-01）<https://club.fnnas.com/forum.php?mod=viewthread&tid=50061>；实况备份为 HEIC + MOV <https://club.fnnas.com/forum.php?mod=viewthread&tid=28850>；FN Connect HTTPS 说明 <https://www.cnblogs.com/Yogile/p/19174147>、<https://knightli.com/2026/04/04/fnos-remote-access-public-ip-vs-fn-connect/>；fnOS ARM 公测（2026-02-10）<https://www.ithome.com/0/920/921.htm>

### Apple 与 WebKit

- PHAssetResource、PHAssetResourceType（`photo`、`fullSizePhoto`、`pairedVideo`、`fullSizePairedVideo`）：<https://developer.apple.com/documentation/photos/phassetresource>、<https://developer.apple.com/documentation/photos/phassetresourcetype>
- ARKit `detectionImages`（建议约 100 张以内）、`maximumNumberOfTrackedImages`（最多 4 张）：<https://developer.apple.com/documentation/arkit/arworldtrackingconfiguration/detectionimages>、<https://developer.apple.com/documentation/arkit/arimagetrackingconfiguration/maximumnumberoftrackedimages>、<https://developer.apple.com/documentation/arkit/arreferenceimage>
- Apple Developer Program：<https://developer.apple.com/programs/>
- WebKit 文件上传面板（main@d0f9fb7，2026-11-27 获取）：<https://github.com/WebKit/WebKit/blob/main/Source/WebKit/UIProcess/ios/forms/WKFileUploadPanel.mm>
- 安全上下文与 `getUserMedia`：<https://developer.mozilla.org/en-US/docs/Web/API/MediaDevices/getUserMedia>

### 引擎、运行时与工具

- MindAR（v1.2.5 发布于 2024-01-16，最后推送 2024-06-11）：<https://github.com/hiukim/mind-ar-js>
- node-canvas 发布资产（2.11.2 仅 linux-glibc-x64；3.2.3 于 2026-03-31 发布，含 linux-arm64）：<https://github.com/Automattic/node-canvas/releases>
- Three.js 文档：<https://threejs.org/docs/>
- Node.js 发布计划：<https://github.com/nodejs/Release/blob/main/schedule.json>；`node:sqlite`：<https://nodejs.org/docs/latest-v22.x/api/sqlite.html>
- Python 版本周期：<https://peps.python.org/api/release-cycle.json>；Temurin 支持周期：<https://adoptium.net/support/>（经 <https://endoflife.date/eclipse-temurin> 汇总）
- Tomcat `unixDomainSocketPath`：<https://tomcat.apache.org/tomcat-10.1-doc/config/http.html>
- FFmpeg Changelog 与下载页（最新稳定版 9.1，2026-11-20）：<https://github.com/FFmpeg/FFmpeg/blob/master/Changelog>、<https://ffmpeg.org/download.html>、<https://ffmpeg.org/documentation.html>
- sharp 安装说明与更新日志（预编译包格式不含 HEIC）：<https://sharp.pixelplumbing.com/install>、<https://sharp.pixelplumbing.com/changelog>
- tus 官方实现：<https://github.com/tus/tusd>、<https://github.com/tus/tus-node-server>
- Immich 架构：<https://docs.immich.app/developer/architecture/>

### 资料缺口

- 飞牛帮助中心关于 FN Connect 证书、飞牛相册备份编辑后实况的官方说明，本轮未检索到，相关结论标为社区或待验证。
- fnOS 应用中心实际提供的运行时版本列表无公开文档，列入 V1。
- 统一网关的上传大小、超时和 Range 行为无文档，列入 V2。
