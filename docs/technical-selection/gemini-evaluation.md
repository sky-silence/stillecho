# home-ar-photo 独立技术选型评估报告（Gemini）

> 评估日期：2026-11-27（Asia/Shanghai）  
> 评估范围：基于 `~/MyProjects/photo-ar-poc` 现有 PRD、验证记录、锁定依赖、核心源码及官方公开资料，独立评估四组前后端方案、FPK 部署形态与关键可行性缺口。  
> 证据标注约定：全文关键判断均明确区分 **`[实测]`**（来自本仓库既有验证记录或锁定源码核查）、**`[官方说明]`**（来自官方平台/框架文档）、**`[工程推断]`**（基于已知架构与样本数据的审慎推演，仍需实机验证）。

---

## 1. 结论与前提

### 1.1 推荐结论摘要

- **首选方案：方案 A（TypeScript 前端 + TypeScript / Node.js 后端）+ 原生 FPK + SQLite + 静态随包 FFmpeg 7.x / libheif**。
  - **关键前提与架构硬约束**（直接针对“纯 Node.js 方案”的已知弱点做结构性约束，而非照搬原型）：
    1. **服务端 MindAR 编译必须隔离并剥离 `node-canvas`**：单张参考图编译在独立、短生命周期的 Node 子进程中串行执行（并发默认 `1`，完成后退出释放堆内存）；通过继承 `CompilerBase` 直接喂入 FFmpeg / `libheif` 解码出的灰度像素字节，**彻底去除 `node-canvas`（Cairo/Pango C++ 原生插件）依赖**。
    2. **多目标包采用“单张一次编译 + 毫秒级 MessagePack 合并 + 按相册分包加载”**：避免任何单次增删照片触发整库重编译，同时隔离“应用无张数额度”与“单次加载 `.mind` 目标容量上限”。
    3. **媒体处理完全交由可控版本外部工具**：禁止依赖宿主机 Debian 12 默认 FFmpeg 5.1（不支持分块 HEIC 解码）或 Node.js `sharp` 预编译包（因 HEVC 专利限制默认不含 HEIC 解码器），随 FPK 打包静态编译的 FFmpeg 7.x+ 与 `heif-convert`（`libheif`）。
    4. **原生 FPK 规避易碎 C++ npm addon**：避免强绑定宿主机 Node ABI 的 C++ 原生扩展，SQLite 优先评估随包可控 Node 运行时或经实机验证的稳定驱动，避免 fnOS 升级内置 Node 导致运行崩溃。
- **备选方案：方案 B（TypeScript 前端 + Go 后端）+ 原生 FPK + 纯 Go SQLite（`modernc.org/sqlite`）+ 按需拉起的极简 Node 编译 CLI**。
  - **推荐理由**：Go 在原生 FPK 跨架构单二进制发行、极低日常常驻内存（约 15–40 MB）、高可靠文件流与后台队列控制以及 5–10 年零依赖腐化方面**明显优于 Node.js**；其唯一结构性短板是 MindAR 1.2.5 编译引擎绑定 JS，导致 NAS 端离线编译仍需附带轻量 Node 编译 CLI（或退回客户端浏览器编译）。当 NAS 硬件资源受限、维护者偏好 Go、或长期稳定性权重高于单语言开发效率时，**方案 B 应直接反超成为首选**。
- **部署形态结论：优先采用「原生 FPK」，仅在引入重型原生 CV/AI 栈或确需容器强隔离时退回「Docker 型 FPK」**。
  - **核心依据**：`home-ar-photo` 一期需要通过 fnOS 开放 API（`pickUserFile` / `pickSharedFile` + `trim.file.checkUserACL`）在**运行时动态授权并访问用户个人/共享目录**；原生 FPK 以包用户直接运行于宿主机，与 Windows ACL 动态授权路径、统一网关 Unix Socket（`app.sock`）天然一致，且不触发国内家庭用户拉取 Docker 镜像的网络门槛。Docker 容器因挂载命名空间静态隔离，难以优雅对接运行时动态授权的跨存储池路径，且需额外维护容器内 UID/GID 与宿主机 ACL、Unix Socket 权限对齐。
- **手机原生导入端（轻量 Swift Companion App）定位：按实机验证结果条件触发，非一期默认必建项**。
  - **触发条件**：当实机验证同时确认（1）iOS Safari `<input type="file">` 无法一步取得 Live Photo 的已编辑封面与配对 MOV，**且**（2）飞牛相册手机端备份至 NAS 的目录也无法可靠保留用户调整后的封面帧与配对 MOV 时，才启动轻量 Swift 原生导入端。
  - **必要范围与职责边界**：仅负责通过 `PHPickerViewController` + `PHImageManager`（`version = .current`）+ `PHAssetResourceManager`（优先 `.fullSizePairedVideo`）批量采集并上传至 NAS；**扫码识别、AR 跟踪播放与相册管理继续由跨平台 Web AR 承担**，保持家庭成员免安装即可扫码观看。

### 1.2 哪些新信息会直接改变本推荐？

| 新出现的关键信息 / 条件 | 对推荐方案的直接影响 |
| --- | --- |
| **NAS 实机测得 MindAR CPU 离线编译单张耗时过长（如 > 60 秒）或内存不可控** | 动摇“NAS 端 Node.js 离线编译”核心优势；应改为“浏览器 WebGL 端侧编译 + NAS 端纯 MessagePack 合并”，此时 **方案 B（Go）因单二进制、零 Node 运行时依赖直接反超方案 A**。 |
| **用户明确一期即有 300–1000+ 张照片，且硬性要求“不选相册、全库随手盲扫”** | 必须引入服务端两阶段图像检索（局部特征匹配或视觉向量检索）；**方案 C（Python）** 或“主服务 A/B + Python 检索微模块（Docker FPK）”的优先级显著提升。 |
| **维护者核心主力语言明确为 Go、Python 或 Java，且不熟悉 TypeScript 后端** | 家庭长期项目维护成本远大于理论技术栈优劣：若主熟 Go 则直选 **方案 B**；主熟 Python 且看重图像/去重扩展则可选 **方案 C**；仅在主熟 Java 且 NAS 内存充裕（≥ 8 GB）时考虑 **方案 D（配合 Docker 型 FPK）**。 |
| **目标飞牛 NAS 为低内存 ARM 设备（如 ≤ 2 GB RAM）或系统版本低于 `1.2.0401`** | 低内存显著利好 **方案 B（Go 原生 FPK）**；系统低于 `1.2.0401` 将缺失开放 API 基座，需调整目录授权与网关集成策略。 |
| **fnOS 实机验证确认原生 FPK 难以稳定分发静态 FFmpeg 7.x / `libheif` 或需依赖硬件转码库** | 部署形态从 **原生 FPK** 转向 **Docker 型 FPK**（以预声明挂载根路径换取容器内完全确定的媒体处理环境）。 |

---

## 2. 需求与现状理解

### 2.1 已确认的一期核心需求与关键边界

依据 [PRD.md](../../../photo-ar-poc/docs/PRD.md)，本项目目标是取代有 100 张云端额度限制的米家 AR 相册，打造自有飞牛 NAS 托管的长期家庭成长 AR 相册：

1. **多账号家庭共用一台飞牛 NAS**：成员使用各自飞牛账号，拥有个人 AR 相册，并支持创建共享 AR 文件夹、授权指定家人扫码观看（F11）。
2. **`.fpk` 安装与可配置存储**：通过 `.fpk` 安装至 fnOS，将封面、动态视频与映射持久化至可配置的 NAS 专用目录，支持定期备份至其他存储空间（F01、F02、F12）。
3. **三类素材来源与两套制作路径**：
   - **流程 A1（手机实况照片）**：用户在 iPhone 相册自行调整 Live Photo 封面并打印，再批量导入已打印的实况照片，准确取得**用户最终封面 + 配对动态视频**（F03、F05、F08）。
   - **流程 A2（手机/飞牛目录普通视频）**：裁剪视频片段（暂定上限 1 分钟），从裁剪片段截帧或另选相册图片作封面，先存 NAS 并保留记录，打印后直接勾选已有记录批量登记并复用素材（F03、F04、F06、F07、F08）。
   - **流程 B（飞牛相册素材，一期范围、可行性待验证）**：直接选取飞牛相册中的照片、Live Photo 或视频进入制作流程，产出结果进入 `home-ar-photo` 管理的 AR 相册（F04）。
4. **图片去重与无应用额度限制**：首版优先覆盖内容完全相同的图片去重与复用（F09）；应用不设 AR 照片张数额度，实际规模受存储与识别架构约束。
5. **手机扫一扫 AR 播放**：请求相机权限，识别已授权照片并在照片平面上贴合播放对应动态内容（F10）。
6. **二期预留（本轮不实施）**：人工录入语音或文字纪念、扫码后进入二级页面查看。

### 2.2 现有原型资产与已验证证据

依据 [package.json](../../../photo-ar-poc/package.json)、[VALIDATION.md](../../../photo-ar-poc/docs/VALIDATION.md)、[PHONE_PRINT_VALIDATION.md](../../../photo-ar-poc/docs/PHONE_PRINT_VALIDATION.md) 与 `src/` 源码核查：

- **锁定依赖版本 `[实测]`**：`mind-ar@1.2.5`、`three@0.160.1`、`@tensorflow/tfjs@4.16.0`、`vite@8.3.7`、`@playwright/test@1.65.0`，要求 `Node.js >= 22.12.0`；`.npmrc` 设置 `ignore-scripts=true` 以跳过 `mind-ar` 上游依赖 `canvas@2.11.2` 的原生构建脚本。
- **可直接复用的核心 Web AR 模块（约 300 行高密度工程代码）`[实测]`**：
  - [ar-session.js](../../../photo-ar-poc/src/ar-session.js)：同步交出停止句柄、`AbortController` 取消链路、绕过上游 `Controller` 异步泄露与迟到相机流释放。
  - [ar-view.js](../../../photo-ar-poc/src/ar-view.js) 与 [video-texture.js](../../../photo-ar-poc/src/video-texture.js)：手动管理 `resize` 注销、规避 Three 0.160.1 `VideoTexture` 销毁后递归回调残留并保留 `isVideoTexture = true` GPU 上传路径。
  - [camera.js](../../../photo-ar-poc/src/camera.js)、[playback.js](../../../photo-ar-poc/src/playback.js)、[media.js](../../../photo-ar-poc/src/media.js)：完整的相机权限取消/超时保护、found/lost 竞争态防抖、按原图比例居中贴合算法。
  - [compiler.js](../../../photo-ar-poc/src/compiler.js)：绕过上游 `Compiler` 吞掉 Worker reject 的缺陷，提供浏览器端 WebGL 编译与 90 秒超时保护。
- **已验证证据边界 `[实测]`**：
  - 自动化验证：15/15 单元测试与 7/7 Playwright 真实 WebGL/合成流测试通过；前端构建引擎主包约 `1.72 MB`（gzip 约 `445 KB`）。
  - 桌面预检：`IMG_0679.HEIC`（4032×3024 分块 HEIF，Display P3，转 JPG 后显示尺寸 3024×4032）在开发机 Chrome WebGL 规范化为 `768×1024` 编译耗时约 `12.8 秒`，产物 `.mind` 为 **`537,749 字节`（约 525 KB）**。
  - 真实 iPhone 现场反馈（iPhone 12 Pro / iOS 26.3.1 / Safari，依据用户口头反馈，部分细项未录量化指标）：
    - 预载 `IMG_0676` 独立 JPG + 原始 `IMG_0676.MOV`（2.832 秒，HEVC `hvc1` + 单声道 48 kHz PCM + 轨道旋转 +90°）扫屏幕正常播放，且**覆膜打印件可识别**。
    - 预载 `IMG_0660.MOV`（27.987 秒，HEVC/AAC）4.62 秒截图（1080×1920 JPG）扫屏幕识别并播放正常。
- **明确尚未验证的关键领域**：手机相册直接选取聚合 Live Photo（P12）、纸质打印件的贴合稳定性/音轨/反光细节（P01–P11 多数未实测）、多目标 `.mind` 规模上限、fnOS 打包与账号网关、飞牛目录与飞牛相册接入、手机端 HTTPS 访问路径。

### 2.3 待确认的外部与产品条件

1. **目标硬件与系统基线未知**：用户飞牛 NAS 的 CPU 架构（`x86_64` 还是 `arm64`）、CPU 型号、内存总量、当前 fnOS 版本号（是否 ≥ `1.2.0401`）以及飞牛 App 版本（是否 ≥ `1.34.0`）。
2. **手机网络与 HTTPS 现状未知**：家庭局域网访问 NAS 是否已有可信 HTTPS 域名/证书，还是主要经由 FN Connect 或局域网 HTTP IP 访问。
3. **维护者语言能力未采集**：用户或后续维护者对 TypeScript、Go、Python、Java 与 Swift 的熟练度与维护意愿。
4. **产品细节待定项（PRD 第七节）**：视频是否同时保留裁剪前完整原片、扫码是否接受“先选相册/共享夹”还是强求全局盲扫、相似图/同图多映射规则、备份由飞牛备份中心还是应用内调度承担。

---

## 3. 候选方案对比表

### 3.1 四组方案的职责分工总览

所有四组方案均**100% 复用现有 TypeScript + MindAR 1.2.5 + Three.js 0.160.1 前端 Web AR 扫描与播放资产**，主要差异集中在 NAS 业务服务、识别目标编译编排与后台媒体/检索栈：

| 职责模块 | 方案 A（TS + Node.js） | 方案 B（TS + Go） | 方案 C（TS + Python） | 方案 D（TS + Java） |
| --- | --- | --- | --- | --- |
| **手机端 Web AR 与管理 UI** | TypeScript + Vite + 现有 MindAR/Three.js 渲染与扫描层（可选轻量前端框架如 React/Vue/Preact） | 同左 | 同左 | 同左 |
| **手机原生导入（按触发条件）** | 可选轻量 Swift 导入伴侣（PhotoKit），仅当 Safari 与飞牛备份均无法保真取 Live Photo 时引入 | 同左 | 同左 | 同左 |
| **NAS 业务服务与鉴权网关** | Node.js 22 + Fastify/Hono（监听 `app.sock`，校验 `X-Trim-*` Header 与 `trim.file.checkUserACL`） | Go 1.23+ 标准库/Chi（静态单二进制监听 `app.sock`） | Python 3.12 + FastAPI + Uvicorn（监听 `app.sock`） | Java 17/21 + Spring Boot 3.x（Netty/Jetty 监听 `app.sock` 或本地反代） |
| **识别目标（`.mind`）编译与合并** | 同语言独立 Node 子进程跑定制 `CompilerBase`（无 `node-canvas`）；主服务直接 `@msgpack/msgpack` 毫秒级合并 | 主服务直接 Go MessagePack 合并；NAS 离线编译调用按需 Node CLI 子进程（或前端 WebGL 编译上传） | 主服务直接 Python `msgpack` 合并；NAS 离线编译调用按需 Node CLI 子进程（或前端 WebGL 编译上传） | 主服务直接 Java MessagePack 合并；NAS 离线编译调用按需 Node CLI 子进程（或前端 WebGL 编译上传） |
| **媒体处理（HEIC/裁剪/抽帧/转码）** | 外部子进程调用随包静态 **FFmpeg 7.x+ 与 `heif-convert`（`libheif`）** | 同左 | 视频走静态 **FFmpeg 7.x+**；HEIC/方向/缩略图可直接用 **`pillow-heif` + Pillow** | 外部子进程调用随包静态 **FFmpeg 7.x+ 与 `heif-convert`（`libheif`）** |
| **元数据存储** | SQLite（WAL 模式）+ 清晰目录结构 | SQLite（WAL，纯 Go `modernc.org/sqlite` 零 CGO） | SQLite（WAL，内置 `sqlite3`） | SQLite（`sqlite-jdbc` 含原生库）或嵌入式 H2 |

---

### 3.2 四组方案十维度统一对比表

| 比较维度 | 方案 A：TS + Node.js | 方案 B：TS + Go | 方案 C：TS + Python | 方案 D：TS + Java | 证据与判断依据 |
| --- | --- | --- | --- | --- | --- |
| **1. 一期功能覆盖与开发维护成本** | **最优（单语言栈）**。完全覆盖一期；前后端共享 TS 类型、校验规则与 `.mind` 合并工具，复用现有 Vite/Node 22/Playwright 工具链。假设维护者能用 TS 全栈。 | **良好（双语言但极简）**。覆盖一期；API 契约需 OpenAPI 生成同步，另需维护少量 Node 编译脚本。假设维护者熟悉 Go + TS。 | **良好（开发快但双栈）**。FastAPI + Pydantic 写业务极快，图像处理库现成；同样需维护少量 Node 编译脚本。假设维护者熟悉 Python + TS。 | **偏高（双栈且重）**。一期工程代码量与配置样板最重；仅当维护者日常主战 Java 17/Spring Boot 时个人效率高，否则心智负担最大。 | `[实测]` 现有仓库全为 JS/ESM/Node 22；`[工程推断]` 单语言栈可减少契约漂移与双构建链维护。 |
| **2. fnOS 打包与运行（FPK）** | **良好（有条件）**。fnOS 官方原生示例支持 Node.js（`nodejs_v22`）；须避免原生 C++ npm addon（`canvas`/`sharp`/`better-sqlite3`）以免跨架构或系统升级 ABI 断裂；静态 FFmpeg 按 `x86`/`arm` 分包。 | **最优**。`CGO_ENABLED=0` 静态单二进制 + 纯 Go SQLite 零宿主库依赖，交叉编译 `x86`/`arm` 极简；仅在启用 NAS 离线编译时需附带 Node 运行时声明（`install_dep_apps=nodejs_v22`）。 | **中等偏复杂**。fnOS 内置 `/var/apps/python312` 可复用 `[官方说明]`；但 `pillow-heif`/OpenCV 等 C 扩展 wheel 强绑定 CPU 架构与 Python 小版本（`cp312`），跨版本升级脆弱。 | **较差（原生 FPK）**。需打包 `jlink` JRE（增加 ~60–150 MB）或依赖宿主 Java 运行时；冷启动慢；通常更偏向 Docker 型 FPK。 | `[官方说明]` fnOS `manifest` 支持 `platform=x86/arm/all`、`install_dep_apps` 与内置运行时；`[实测]` `mind-ar` 默认依赖 `canvas` 已被 `.npmrc` 跳过。 |
| **3. 身份与文件权限** | **良好（原生适配）**。`http.createServer().listen(sock)` 原生监听统一网关 `app.sock`，读取 `X-Trim-Userid/Username/Isadmin`，调用 `trim.file.checkUserACL` 做二次校验。 | **最优（强类型+原生适配）**。`net.Listen("unix", sock)` 原生支持，权限校验与路径沙箱防护易通过强类型和单测强制收敛。 | **良好（原生适配）**。Uvicorn 原生支持 `--uds app.sock`，逻辑同 A/B。 | **中等（有适配摩擦）**。Spring Boot 默认 Tomcat 面向 TCP，监听 Unix Socket 需切 Netty/Jetty 扩展或加反代；鉴权框架本身成熟但偏重。 | `[官方说明]` fnOS 统一网关通过 `gatewaySocket`（Unix Socket）注入 `X-Trim-*` Header，应用须自做业务授权与路径校验。 |
| **4. 手机体验（扫码/播放/Live Photo）** | **四方案一致**。核心取决于浏览器 HTTPS 安全上下文、iOS Safari/飞牛 WebView 对 `getUserMedia` 与 HEVC/H.264 播放的支持，以及 Live Photo 采集路径（Web/飞牛备份/可选 Swift 伴侣）。 | 同左 | 同左 | 同左 | `[实测]` iPhone Safari HTTPS 下可识别并播 MOV；`[官方说明]` WebKit `WKFileUploadPanel` 与 `getUserMedia` 限制与后端语言无关。 |
| **5. 飞牛素材集成（目录与飞牛相册）** | **四方案一致（依赖 fnOS API 与文件系统能力）**。普通目录通过官方 JS SDK `pickUserFile`/`pickSharedFile` + 后端 ACL 检查；飞牛相册无公开官方 API，一期降级扫描授权备份目录并用 EXIF/MOV 元数据配对 Live Photo。 | 同左（Go 遍历大目录与并发读取文件元数据性能略优） | 同左（Python 读取 Apple MakerNote EXIF 与 HEIC 元数据库最顺手） | 同左 | `[官方说明]` fnOS `v1.2.0401` 开放 API 涵盖文件授权与 ACL 检查，未公开飞牛相册业务 API；社区 `/p/api/v1/gallery/*` 属非公开接口。 |
| **6. 媒体处理（裁剪/抽帧/HEIC/转码）** | **良好（靠外部工具）**。业务层编排随包静态 FFmpeg 7.x+ 与 `heif-convert`；**注意 `sharp` 默认不支持 HEIC** `[官方说明]`，不可误选。 | **良好（靠外部工具）**。`exec.CommandContext` 管控 FFmpeg 进程组超时、取消与 stderr 进度解析非常稳健，内存零额外膨胀。 | **最优（混合优势）**。视频处理仍交 FFmpeg 7.x+；但 HEIC 解码、EXIF 方向、Display P3 转换与感知哈希去重可用 `pillow-heif`+Pillow 原生一站完成。 | **良好（靠外部工具）**。通过 `ProcessBuilder` 编排 FFmpeg 7.x+ / `heif-convert`，与 A/B 底层一致，无额外语言优势。 | `[官方说明]` Debian 12 默认 FFmpeg 5.1；FFmpeg 7.0+ 才原生支持分块 HEIF/HEIC；`sharp` 预编译包因 HEVC 专利不含 HEIC 解码。 |
| **7. 识别目标生成与规模增长** | **一期最优 / 远期中等**。原生复用 MindAR 1.2.5 编译（单张一次编译 + MessagePack 合并 + 按相册分包）；但离线编译跑纯 JS CPU `FakeShader` 较慢；远期千张级服务端视觉检索生态弱于 Python。 | **一期中等 / 远期中等**。多目标合并毫秒级；但离线编译仍需调用 Node CLI（或端侧编译）；远期视觉检索可接 ONNX Runtime 或外置服务。 | **一期中等 / 远期最优**。一期同样需调用 Node CLI 编译 `.mind`；但照片增长到 500–5000 张需**两阶段视觉检索**时，OpenCV/ORB/FLANN/ONNX 生态碾压其余三组。 | **一期偏弱 / 远期偏弱**。既需外置 Node CLI 编译 `.mind`，在轻量本地视觉检索生态上也不如 Python/C++ 便利。 | `[实测]` MindAR 1.2.5 源码核实：`.mind` v2 为独立数组 msgpack；匹配为 O(N) 线性遍历；离线内核仅注册 `cpu` 纯 JS 后端；`IMG_0679` 单包 537 KB。 |
| **8. 后台任务与可靠性** | **中等偏良（靠架构补齐）**。须用 SQLite 持久化任务表 + 独立子进程池（编译并发=1、转码并发=1~2）防止阻塞事件循环和 OOM；依赖设计纪律。 | **最优**。Goroutine 并发池 + `context` 取消 + SQLite 任务状态机天然稳健，无事件循环阻塞风险，长时间运行内存几乎无泄漏。 | **良好**。`asyncio` + 子进程池或轻量 SQLite Worker 进程可满足家庭负载；须注意避免在 ASGI 主事件循环内做同步图像 CPU 计算（受 GIL 影响）。 | **良好（架构重）**。线程池、事务与调度机制极成熟，但在低并发家庭 NAS 上属于大炮打蚊子。 | `[工程推断]` 家庭 NAS 并发低但单任务（编译/转码）重 CPU/内存，核心可靠性来自“SQLite 状态机 + 独立子进程 + 并发限流”，语言本身仅影响实现难度与进程稳定性。 |
| **9. 存储、备份与长期可迁移性** | **四方案均推荐一致存储架构**：SQLite（WAL）存元数据 + 明文可读目录存原件/派生件/单目标 `.mind`；支持原始目录“引用或复制”策略，定期导出 SQLite 在线快照（`.backup`）配合 fnOS 备份中心。 | 同左（单二进制内置恢复校验 CLI 极其顺手） | 同左 | 同左 | `[工程推断]` 长期可迁移性取决于“原始素材与自描述元数据解耦”，与后端语言无关；`.mind` 为可重建派生缓存，无需强制跨代绑定。 |
| **10. 运行开销与长期维护** | **轻量中等**。常驻内存中等（约 60–120 MB）；依赖树较深（数百 npm 包），长期安全升级需维护 lockfile；单语言维护心智负担最低。 | **极佳**。常驻内存最低（约 15–40 MB）、单二进制体积小、Go 向后兼容性极强，5–10 年维护最省心（但须兼顾辅助 Node 编译脚本）。 | **中等**。常驻内存约 80–200 MB；Python 虚拟环境与原生 wheel 随系统升级存在兼容维护成本。 | **偏重**。常驻内存约 200–400 MB+、含 JRE 体积大、启动慢，在入门 NAS 上资源性价比最低。 | `[工程推断]` 详细分工作负载估算见 3.4 节，均须实机采集验证。 |

---

### 3.3 原生 FPK vs Docker 型 FPK 专项对比

| 维度 | 原生 FPK（推荐） | Docker 型 FPK（备选） | 依据与说明 |
| --- | --- | --- | --- |
| **fnOS 权限与动态目录授权（决定性差异）** | **原生无缝支持**。以 `run-as: package` 专用包用户运行，用户通过 `pickUserFile` 运行时动态授权任意存储池目录后，应用进程立即可按 Windows ACL 读取并配合 `trim.file.checkUserACL` 校验。 | **存在结构性摩擦**。容器挂载卷在 `docker-compose.yaml` 中静态声明，难以动态穿透用户后续授权的跨卷任意路径（除非挂载整个 `/vol1` 破坏最小权限）；且容器 UID/GID 须与宿主机 Windows ACL 精确对齐。 | `[官方说明]` fnOS 权限文档及开放 API `pickUserFile` / `TRIM_DATA_SHARE_PATHS` 机制；`[工程推断]` 挂载命名空间差异需实机验证。 |
| **统一网关 `app.sock` 接入** | 直接监听 `${TRIM_APPDEST}/app.sock`，无跨命名空间权限问题。 | 官方支持挂载 `${TRIM_APPDEST}` 共享 Unix Socket `[官方说明]`，但容器内外用户/权限位处理不当易出现网关 502/Permission Denied。 | `[官方说明]` fnOS 统一网关文档。 |
| **国内家庭用户安装体验** | **一步本地安装，零外网镜像依赖**。上传 `.fpk` 即可运行，无 Docker Hub 超时失败痛点。 | **强依赖镜像可达性**。国内网络拉取 Docker Hub/GHCR 易失败，需额外部署国内镜像源或将镜像打成离线 tar（使 `.fpk` 体积暴增数百 MB）。 | `[官方说明]`/`[工程推断]` fnOS 社区 Docker 加速源配置现状。 |
| **原生媒体依赖（FFmpeg 7.x / libheif）可控性** | **需工程兜底**。不可依赖宿主 Debian 12 的 FFmpeg 5.1，必须将对应架构的静态 FFmpeg 7.x+ 和 `libheif` 打入 `app/` 目录，并按 `x86` / `arm` 分别出包。 | **确定性最高**。Dockerfile 锁定全部系统库、FFmpeg、libheif 与编译工具，`manifest` 用 `platform=all` + 多架构镜像。 | `[官方说明]` Debian 12 仓库 FFmpeg 5.1；FFmpeg 7.0+ 支持分块 HEIC。 |
| **资源占用与硬件隔离** | 无 Docker Daemon 与镜像层冗余，内存占用低；资源限流靠子进程并发数与 `nice`/`ionice` 软控制。 | 额外占用镜像磁盘（约 250–600 MB+），但可用 Compose `cpus`/`mem_limit` 做 cgroup 硬隔离，防止转码/编译影响 NAS 其他服务。 | `[工程推断]` 基于容器运行时机制。 |
| **备份与升级数据保留** | 映射/配置放 `${TRIM_PKGVAR}`，用户可见素材放 `TRIM_DATA_SHARE_PATHS` / 用户配置目录，升级只替换 `target`。 | 同通过 `${TRIM_PKGVAR}` 与共享目录卷映射保留数据；但升级涉及重新拉镜像与容器重建。 | `[官方说明]` fnOS FPK 目录规范。 |

---

### 3.4 相同工作负载下的运行开销评估

> **假设基线 `[工程推断]`**：典型家庭飞牛 NAS（如 Intel N100 4C4T 或 ARM RK3588，4–8 GB RAM）；单张照片为 12MP HEIC（转 768×1024 JPG 编译），单段视频为 30 秒 1080p HEVC MOV；所有数据均为基于各运行时特性与本地 PoC 样本的工程量级估计，**非 fnOS 实机实测值**，具体数值须由第 6 节基准测试补齐。

| 工作负载 | 方案 A（TS/Node.js 原生 FPK） | 方案 B（Go 原生 FPK + 按需 Node CLI） | 方案 C（Python 原生 FPK + 按需 Node CLI） | 方案 D（Java Docker/原生 FPK + 按需 Node CLI） |
| --- | --- | --- | --- | --- |
| **安装包 / 运行时磁盘体积** | 约 80–150 MB（含静态 FFmpeg + 精简 `node_modules`；复用 `nodejs_v22` 可省 ~70 MB）`[工程推断]` | 约 70–130 MB（Go 二进制 ~20 MB + 静态 FFmpeg + 极简编译依赖，复用 `nodejs_v22`）`[工程推断]` | 约 120–220 MB（复用 `python312` + wheels + 静态 FFmpeg + 编译依赖）`[工程推断]` | 约 220–450 MB（含 JRE/容器镜像 + 静态 FFmpeg + 编译依赖）`[工程推断]` |
| **日常扫码（1–2 家人，低 QPS，托管静态页 + `.mind` + Range 视频流）** | 常驻内存约 60–120 MB，CPU < 3%；识别计算全部在手机浏览器完成 `[实测/推断]` | 常驻内存约 15–40 MB，CPU < 1%；内存占用最低 `[工程推断]` | 常驻内存约 80–180 MB，CPU < 3% `[工程推断]` | 常驻内存约 200–400 MB，CPU < 3% `[工程推断]` |
| **批量导入（一次导入 30 张 Live Photo，含上传、SHA-256 去重、HEIC 封面导出）** | I/O 与 `heif-convert`/FFmpeg 占主导；Node 流式落盘内存峰值 ~150–250 MB；四方案耗时瓶颈均在磁盘 I/O 与 HEIC 解码 `[工程推断]` | 流式哈希与并发 I/O 最稳，业务进程峰值 ~60–100 MB；总体耗时同样取决于 HEIC 解码器 `[工程推断]` | `pillow-heif` 多进程解码 HEIC 效率高，内存峰值 ~200–350 MB `[工程推断]` | 业务吞吐充足，JVM + 子进程总峰值 ~350–600 MB `[工程推断]` |
| **目标编译（NAS 端编译 1 张 `768×1024` `.mind`）** | **瓶颈完全一致**：均跑 MindAR 纯 JS CPU `FakeShader`（参考开发机 Mac Chrome WebGL 实测 `12.8s` `[实测]`，低功耗 NAS 单核 CPU 预计需 `20–90s` `[工程推断]`），单核满载、子进程峰值 ~250–450 MB，完成后子进程退出释放 | 同左（按需拉起同一 Node 编译子进程，完事即退出） | 同左（按需拉起同一 Node 编译子进程，完事即退出） | 同左（按需拉起同一 Node 编译子进程，完事即退出） |
| **视频处理（裁剪 1 分钟内 1080p HEVC MOV + 精确抽帧 + 转码 H.264/AAC MP4）** | **瓶颈完全在 FFmpeg**：4 方案表现几乎相同；软解软编 1 分钟 1080p 在 N100 预计占多核 CPU 15–45 秒、FFmpeg 峰值内存 ~150–300 MB；开启 VAAPI/QSV 硬件加速（`join-groups: video,render`）可大幅降载 `[工程推断]` | 同左 | 同左 | 同左 |
| **备份与恢复（SQLite 快照 + 专用目录同步）** | SQLite 在线 `.backup` 秒级完成，大文件增量同步交由 fnOS 备份中心或 `rsync`，与语言无关 `[工程推断]` | 同左 | 同左 | 同左 |

---

## 4. 推荐方案职责图

以下展示首选方案（方案 A：TypeScript 前端 + Node.js 后端 + 原生 FPK，以及条件触发的轻量 Swift 导入端）的核心职责划分与数据流：

```mermaid
flowchart LR
    subgraph Mobile["手机端 (iOS / Android)"]
        WebUI["Web 管理与制作页 (TS + Vite)"]
        WebAR["Web AR 扫码与播放 (MindAR 1.2.5 + Three.js)"]
        SwiftApp["可选: 轻量 Swift 导入端 (PhotoKit, 条件触发)"]
    end

    subgraph FnOS["飞牛 NAS (fnOS 原生 FPK · run-as: package)"]
        Gateway["fnOS 统一网关 (登录态校验 + 注入 X-Trim-* Header)"]
        ApiSvc["Node.js 业务服务 (监听 app.sock + 权限/去重/相册/任务调度)"]
        MediaWorker["媒体处理子进程 (静态 FFmpeg 7.x + libheif)"]
        MindWorker["MindAR 离线编译子进程 (定制 CompilerBase, 无 node-canvas, 并发=1)"]
        PackMerger["MessagePack 合并器 (按相册/授权实时拼装多目标 .mind)"]
    end

    subgraph Storage["NAS 存储与备份"]
        SQLite["SQLite WAL (相册/映射/授权/哈希/任务队列)"]
        AppDir["应用专用目录 (原始素材 + 兼容 MP4 + 封面 + 单目标 .mind)"]
        FnDir["用户授权的飞牛目录 / 飞牛相册备份目录 (ACL 受控读取)"]
        Backup["定期备份目标 (fnOS 备份中心 + DB 快照)"]
    end

    WebUI -->|"HTTPS + 统一网关"| Gateway
    WebAR -->|"HTTPS 读授权 .mind 包与 Range 视频"| Gateway
    SwiftApp -.->|"仅当 Web 与飞牛备份均无法取全 Live Photo"| Gateway
    Gateway -->|"Unix Socket (app.sock)"| ApiSvc

    ApiSvc -->|"鉴权 trim.file.checkUserACL"| FnDir
    ApiSvc -->|"视频裁剪 / 抽帧 / HEIC 转码"| MediaWorker
    ApiSvc -->|"单张参考图编译"| MindWorker
    ApiSvc -->|"合并当前用户可见目标"| PackMerger

    MediaWorker --> AppDir
    MindWorker --> AppDir
    PackMerger --> AppDir
    ApiSvc <--> SQLite
    AppDir -.-> Backup
    SQLite -.->|"在线一致快照"| Backup
```

---

## 5. 关键依赖与可行性缺口

本节严格区分**所有方案共同面对的底层难点（换任何后端语言都无法消除）**与**特定方案独有的工程成本**。

### 5.1 所有方案共有的核心难点（换后端语言不能解决）

#### 缺口 1：iPhone 聚合 Live Photo（含已编辑封面帧）的完整导入
- **证据与根因**：
  - `[官方说明]` Apple PhotoKit（`PHAssetResource`）将 Live Photo 拆为静态图与视频两类独立资源，且区分原始版（`photo`、`pairedVideo`）与当前编辑渲染版（`fullSizePhoto`、`fullSizePairedVideo`）；更改封面帧（Make Key Photo）需要通过 `PHImageManager`（`options.version = .current`）或渲染后资源获取，直接读取底层原始资源或部分第三方同步工具容易回退到拍摄初始帧。
  - `[官方说明]` iOS Safari / `WKWebView` 的 `<input type="file">` 底层经 `WKFileUploadPanel` 调用 `PHPickerViewController`，HTML `FileList` 规范不支持聚合 Live Photo 对象，通常仅交付静态图片而丢失配对 MOV。
  - `[官方说明]` Apple 快捷指令（Shortcuts）直接拆解 Live Photo 同样存在丢失自定义 Key Frame 或裁剪记录的常见局限，除非先在系统相册手工“存储为视频”。
- **可行性路径**：**优先级排序**为：① 先实测 Safari P12 与“飞牛相册手机备份是否同时保留已编辑封面 + 配对 MOV”；② 若飞牛备份完整保留，则以流程 B（授权备份目录扫描配对）作主力，手机端提供“选封面 + 选视频”手工兜底；③ 若两者均不可靠，**再触发极简 Swift 导入伴侣 App**（须向用户说明 Apple 开发者账号每年 99 美元分发成本或 7 天免费侧载限制）。

#### 缺口 2：飞牛相册（流程 B）无公开官方业务 API
- **证据与根因**：
  - `[官方说明]` 依据 `developer.fnnas.com`（及同步文档镜像 `ckcoding/fnnas-docs`），fnOS 自 `1.2.0401`（App `1.34.0`）开放了应用 API 基座，当前公开范围覆盖：`api-scope` 声明、前端 JS SDK（`pickSharedFile`、`pickUserFile`、页面路由/UI 交互）及后端 ACL 接口（`trim.file.checkUserACL`、`trim.file.convertPath`）。**官方公开文档中未见正式的飞牛相册时间线/相簿/Live Photo 查询 API**。
  - `[官方说明]` 社区第三方项目（如 `fnphoto-tv`）调用的 `/p/api/v1/gallery/timeline` 等接口属**未公开的内部接口**，存在随系统升级失效、鉴权变更及合规风险，不宜作为产品主路径。
- **可行性路径**：一期流程 B 应落脚在**合规文件系统层**——利用官方 `pickUserFile` 授权用户的飞牛相册底层备份目录，由应用索引该目录并通过**文件名 + 图片 EXIF `ContentIdentifier` + MOV `com.apple.quicktime.content.identifier`** 还原 Live Photo 配对。后端预留 `MediaSourceProvider` 抽象接口，待飞牛正式开放相册 API 后平滑切换。

#### 缺口 3：手机扫码入口的 HTTPS 安全上下文与飞牛 App WebView 兼容性
- **证据与根因**：
  - `[官方说明]` WebKit 与现代浏览器强制要求 `navigator.mediaDevices.getUserMedia()` 运行在 **Secure Context（HTTPS）** 下，局域网纯 HTTP IP 必然失败。
  - `[官方说明]` iOS `WKWebView` 自 iOS 14.3 起支持 `getUserMedia`，但依赖宿主 App 正确声明 `NSCameraUsageDescription`、`allowsInlineMediaPlayback = true` 与自动播放策略；飞牛手机 App 内嵌 WebView 是否允许第三方 FPK 页面直接开启后置摄像头并稳定跑 WebGL + 有声视频，**目前无官方明文承诺，必须实机验证**。
- **可行性路径**：优先走 fnOS 统一网关（复用系统登录态与 FN Connect / 局域网 HTTPS 域名）；若飞牛 App WebView 限制相机或 WebGL，则必须支持“从飞牛 App 跳转手机 Safari（使用可信 HTTPS 地址）”作为扫码主入口，并通过短时签发的一次性换票 Token 或 HTTPS 网关会话保持免重复登录体验。

#### 缺口 4：MindAR 1.2.5 的多目标规模上限与上游维护风险
- **证据与根因 `[实测]`**（来自本仓库锁定 `node_modules/mind-ar` 1.2.5 源码）：
  1. `controller.worker.js` 在未跟踪状态下，每一帧都对 `matchingDataList` 中的全部目标执行 **O(N) 线性遍历匹配**。
  2. `tracker.js` 初始化时为全部 N 个目标**预建 WebGL Tensor（`featurePointsListT`、`imagePixelsListT`）**，且 `dummyRun` 在启动时对 `0..N-1` 全部执行一遍追踪预热。
  3. 单张 `768×1024` 照片（`IMG_0679`）编译出的 `.mind` 体积达 **`537,749 字节`（约 525 KB）**（源码 `compiler-base.js` 注释亦坦言未对灰度图做有效压缩）。若一次性加载 100 张 ≈ 52 MB、500 张 ≈ 260 MB，在 iOS Safari 中极易触发页面内存 OOM 崩溃与数秒级首帧识别延迟。
  4. `mind-ar` npm 最新版本停留在 `1.2.5`（GitHub 仓库最后活跃提交约在 2024 年中），属于**低频维护/停滞状态**，后续浏览器 WebGL / iOS Safari 行为变更可能需要团队自行打 patch 或封装替代接口。
- **架构解法（必须分清两个概念）**：
  - **应用总照片规模（无额度限制）**：存 500、5000 张照片完全由 NAS 磁盘与 SQLite 决定。
  - **单次扫码加载的目标规模（受手机内存与 O(N) 匹配约束）**：
    - **一期主方案（分包加载）**：按“个人 AR 相册 / 共享 AR 文件夹 / 最近已打印”划分扫码范围，后端根据当前登录用户权限定向拼装目标 `.mind` 包（单包建议先通过实机压测确定安全上限，预估 20–50 张以内体验流畅），**同时天然避免把其他家人的私密照片特征暴露到不相关的 `.mind` 包中**。
    - **二期/增长期扩展方案（两阶段检索）**：当用户跨相册全局扫码需求强烈且总照片破百时，客户端取样帧发给 NAS 后端做轻量图像检索（锁定 Top 1–3 候选），仅下发对应单目标 `.mind`（~0.5–1.5 MB）进入 MindAR 6DoF 稳定跟踪播放。

#### 缺口 5：HEIC / HEVC / PCM-in-MOV 的跨平台媒体兼容
- **证据与根因**：
  - `[实测]` 用户真实素材 `IMG_0679.HEIC` 为 4032×3024 分块 HEIF（Display P3），`IMG_0676.MOV` 为竖屏旋转 +90° 的 HEVC + 单声道 48 kHz 线性 PCM。
  - `[官方说明]` fnOS 底层为 Debian 12 Bookworm，默认软件源 FFmpeg 为 **5.1.x**；而 FFmpeg 直到 **7.0** 才原生支持分块 HEIF/HEIC 静态图解码。
  - `[工程推断]` 原始 MOV（HEVC + PCM）在 iPhone Safari 已实测可播，但在 Android Chrome 或老旧设备上兼容性参差；且视频裁剪涉及非关键帧精确切割与旋转矩阵（`displaymatrix`）归一化。
- **架构解法**：保存原始文件不破坏，同步生成面向 Web AR 播放的标准化派生件（**H.264 `yuv420p` + AAC 的 MP4，开启 `-movflags +faststart`，方向烘焙进像素**）及规范化 sRGB JPEG 封面，底层统一依赖随包静态分发的 **FFmpeg 7.x+ 与 `libheif`（`heif-convert`）**。

#### 缺口 6：同 NAS 多账号权限隔离与共享安全边界
- **证据与根因**：
  - `[官方说明]` 应用进程以单一专用包用户（`run-as: package`）运行，而家庭成员各自登录不同飞牛账号。统一网关仅做**身份认证（Authentication）**并注入 `X-Trim-Userid` / `X-Trim-Isadmin`，**不替应用做业务鉴权（Authorization）**。
- **架构解法**：
  - 严禁仅靠前端传参判断用户，也严禁把全家照片合并进同一个全局 `.mind` 文件！
  - 每个请求必须按 `X-Trim-Userid` 校验：目录读取前调 `trim.file.checkUserACL`；应用内视频、封面、单目标 `.mind` 和拼装多目标 `.mind` 的下载接口均须逐条校验“归属当前用户”或“位于已明确授权给当前用户的共享 AR 文件夹内”。

---

### 5.2 特定方案特有的成本与风险（重点审视 Codex 推荐的 Node.js 弱点）

| 方案 | 该方案特有的隐藏风险 / 成本 | 能否通过换语言解决？ | 工程缓解措施 |
| --- | --- | --- | --- |
| **方案 A（Node.js）**<br>*（对 Codex 初步建议的专项反向审视）* | 1. **离线编译慢且容易踩 `node-canvas` 坑**：源码实证 MindAR 离线编译仅支持纯 JS `cpu` 后端（不可直接用 `tfjs-node` 或 WASM 加速），且官方 `OfflineCompiler` 强依赖难跨架构打包的 `node-canvas`。<br>2. **误选 `sharp` 解 HEIC 会直接翻车**：预编译 `sharp` 不支持 HEIC 解码。<br>3. **原生插件 ABI 与依赖树腐化**：若用 `better-sqlite3` 等 C++ addon，宿主机 Node 升级会引发 ABI 崩溃；`node_modules` 依赖链较长。<br>4. **事件循环阻塞与内存驻留**：编译或大 Buffer 操作若放在主进程会拖垮扫码响应。<br>5. **远期大规模 CV 检索生态偏弱**。 | 换 Go 可解决 3、4 并显著降低常驻内存，但解决不了 1（反而变成双运行时）；换 Python 可解决 2（HEIC）与 5（CV 检索），但同样解决不了 1 且引入 wheel ABI 风险。 | ① 定制 `CompilerBase` 绕开 `node-canvas`；② 独立短生命周期编译子进程（并发=1）；③ HEIC/视频全交静态 FFmpeg 7.x + `libheif`；④ 严禁引入易碎原生 addon（优先评估随包固定 Node 运行时或内置 `node:sqlite`）。 |
| **方案 B（Go）** | 1. **MindAR 离线编译必须引入第二个运行时（Node.js CLI）**，削弱单二进制纯净度；若全改前端编译，则牺牲流程 B 与批量导入体验。<br>2. **前后端双语言栈**：需维护 OpenAPI 契约同步与两套构建/测试链路。 | 换 Node.js 可彻底消除双运行时与双语言栈。 | 将 Node 编译脚本封装为极简无状态 CLI（约 100 行，仅依赖 `@tensorflow/tfjs` + `mind-ar` + `@msgpack/msgpack`），视为与 FFmpeg 平级的外部工具。 |
| **方案 C（Python）** | 1. **同样无法原生编译 `.mind`**（Python + Node.js 双解释器）。<br>2. **原生 FPK 打包 C 扩展 wheel（`pillow-heif`/OpenCV）跨架构与跨 Python 小版本脆弱**。<br>3. **GIL 与内存开销**略高于 Go。 | 换 Docker 型 FPK 可解决 2；换 Node.js 可解决 1；换 Go 可解决 2、3。 | 若选 Python，优先采用 Docker 型 FPK 或严格锁定自带独立 Python 环境而非依赖宿主机升级。 |
| **方案 D（Java）** | 1. **JVM 常驻内存（200–400 MB+）与冷启动耗时**与家庭轻量 NAS FPK 不匹配。<br>2. **最重的多运行时组合**（JVM + Node.js 编译 + FFmpeg）。<br>3. **Unix Socket 网关接入不如 Node/Go 顺滑**。 | 换 Node.js / Go 可立即消除上述全部成本。 | 仅在维护者高度专精 Java 且 NAS 内存 ≥ 8 GB 时，用 Docker 型 FPK + 轻量化运行时（如精简堆参数或 Quarkus/Javalin）缓解。 |

---

## 6. 最小验证清单

以下验证任务按**对技术选型与一期架构的决定性优先级**排序，均设计为低成本、可独立执行的最小实验，供用户裁定执行顺序：

| 编号 | 验证目标 | 所需环境 | 最小步骤概述 | 明确通过 / 判定条件 | 影响的架构决策 |
| --- | --- | --- | --- | --- | --- |
| **V1** | **fnOS 实机环境摸底 + 原生 FPK 统一网关 & 动态目录 ACL 链路** | 目标飞牛 NAS 实机 + 两个家庭飞牛账号（管理员 + 普通成员）+ 飞牛手机 App | 1. 记录 NAS 型号、CPU 架构、内存、fnOS 版本（是否 ≥ `1.2.0401`）、系统预装运行时（`node`/`python3`/`ffmpeg` 版本）。<br>2. 用最小 Hello-World 原生 FPK 注册 `gatewayPrefix` + `app.sock`，配置 `run-as: package`。<br>3. 分别用两个账号访问并验证收到的 `X-Trim-Userid/Username/Isadmin` Header；调用前端 JS SDK `pickUserFile` 授权个人视频目录，后端调用 `trim.file.checkUserACL` 并读取文件。 | 1. 两个账号收到准确且互不串号的 `X-Trim-*` Header。<br>2. 包用户可读已授权目录、不可越权读未授权目录，ACL 检查返回准确。 | 确认**原生 FPK + 统一网关 + 官方目录授权**可行性；若系统版本不足或 API 行为不符则调整权限方案。 |
| **V2** | **手机端入口 HTTPS、相机 `getUserMedia` 与飞牛 App 内嵌 WebView 兼容性** | 目标飞牛 NAS + iPhone 12 Pro（及家中 Android 机如有）+ 飞牛 App 与系统 Safari | 1. 通过 V1 最小页分别在① 飞牛 App 内嵌页面（局域网与 FN Connect）、② 手机 Safari（局域网 HTTPS 与 FN Connect）、③ 添加到主屏幕 PWA 下，请求后置摄像头、渲染简单 WebGL 并播 `IMG_0676.MOV` 与转码后 H.264/AAC MP4（含开启声音）。 | 记录每种入口能否正常开启后置相机、无黑屏、无安全上下文报错、正常有声播放；至少有一条**家人零配置可用**的稳定 HTTPS 扫码入口。 | 决定扫码主入口是**飞牛 App 内嵌**还是**跳转外部 Safari + 会话换票**，以及是否需要视频统一转码。 |
| **V3** | **iPhone Live Photo（含已修改封面帧）导入：Safari vs 飞牛相册备份实测** | iPhone 相册内准备 3 张**手动改过封面帧**的 Live Photo + 飞牛相册 App 自动备份 | 1. **Safari 直选（P12）**：在 iPhone Safari `<input type="file" multiple>` 选取该 3 张实况照片，检查 JS `FileList` 实际收到的文件名、MIME、是否含 MOV、封面是否为修改后帧。<br>2. **飞牛相册备份核查**：将同一批照片备份至飞牛相册，SSH 或文件管理器检查底层备份目录中的文件结构、HEIC/JPG 封面是否为**改后封面**、同名 MOV 与 `ContentIdentifier` 是否完整。 | 明确判定：① Safari 直选是否丢 MOV；② 飞牛相册备份目录是否同时完整保留“修改后封面 + 配对 MOV”。 | **直接决定是否触发建设轻量 Swift 原生导入端**，以及流程 B（扫描飞牛相册备份目录）的保真度。 |
| **V4** | **NAS 实机 MindAR 离线编译（无 `node-canvas`）性能与内存基准** | 目标飞牛 NAS（或同级别 CPU/架构 Linux）+ Node 22 + 静态 FFmpeg 7.x / `heif-convert` + 5 张真实照片（含 `IMG_0676`/`IMG_0679`） | 1. 用静态 FFmpeg 7.x 或 `heif-convert` 将 HEIC 正确旋正并缩放为 `≤ 1024px` 灰度像素，喂给定制 `CompilerBase`（不装 `node-canvas`）产出 `.mind`。<br>2. 记录单张编译耗时、CPU 占用、子进程峰值 RSS，并用现有浏览器 PoC 加载该 `.mind` 验证能识别原图与打印件。 | 1. 无 `node-canvas` 产出 `.mind` 与浏览器实测识别通过。<br>2. 单张耗时可接受（如 ≤ 30–45 秒且内存峰值在 NAS 承受范围内）。 | **决定首选方案 A vs 备选方案 B 的核心分水岭**：若 NAS CPU 编译过慢（> 60 秒）则倾向端侧编译 + Go 后端。 |
| **V5** | **iPhone Safari 多目标 `.mind` 容量上限压测** | iPhone 12 Pro Safari + 真实打印件/屏幕图 + MessagePack 拼装脚本 | 1. 将 1 张目标图与其余真实家庭照片拼装为 `1 / 10 / 25 / 50 / 100` 个目标的合并 `.mind` 包。<br>2. 在 iPhone Safari 分别测：下载解析耗时、`dummyRun` 启动耗时、页面内存稳定性（是否崩溃重载）、对准其中第 1 张和最后 1 张的首次识别延迟、连续跟踪帧率与温升。 | 找到满足“启动 ≤ 3 秒、首帧识别 ≤ 1.5 秒、不崩溃”的最大安全单包目标数 `N_max`。 | 确定一期“按相册分包”的合理单包阈值，以及何时需要启动二期“服务端两阶段视觉检索”。 |
| **V6** | **真实媒体流水线验证（HEIC 色彩方向 + 视频 1 分钟裁剪 + 精确抽帧 + 兼容播放）** | 目标飞牛 NAS + 静态 FFmpeg 7.x+ + `libheif` + `IMG_0676` / `IMG_0660` 原始素材 | 1. 在 NAS 上执行：`IMG_0679.HEIC` 转 sRGB 正向 JPG；`IMG_0660.MOV` 裁剪指定 1 分钟片段并精确抽 4.62 秒帧；`IMG_0676.MOV`（HEVC+PCM）转封装/转码 H.264/AAC MP4。<br>2. 检查输出方向、色彩、音画同步、耗时与 iOS/Android 播放兼容性。 | 1. 封面方向与原图一致无色偏，抽帧时间准确。<br>2. 产出 MP4 在 iOS Safari 与 Android Chrome 均可流式 Range 播放且有声。 | 验证静态媒体工具链在目标 NAS 架构上开箱可用，排除 Debian 12 FFmpeg 5.1 坑。 |

---

## 7. 对其他方案的反向检查

为避免路径依赖，以下主动审视**最可能推翻本报告“首选方案 A（TS + Node.js 原生 FPK）”的四类反例**，并说明在什么条件下其他候选明显更优：

1. **反例一：NAS 实机 MindAR CPU 编译太慢（V4 失败）→ 方案 B（Go）直接胜出**
   - 本报告将方案 A 排在首位，最核心的支点是“NAS 端后台离线编译离不开 Node.js，因此统一为单一 TS 栈最划算”。
   - **如果 V4 实测发现**：在用户实际飞牛 NAS（尤其是低功耗 ARM 或入门双核 x86）上，MindAR 纯 JS `FakeShader` CPU 编译单张超过 60–90 秒甚至触发内存告急，导致产品不得不改为**“手机/电脑浏览器 WebGL 端侧编译 `.mind` 并上传，NAS 仅做毫秒级 MessagePack 合并”**——那么方案 A 最大的同语言红利瞬间消失！此时 **方案 B（Go 单二进制 + 纯 Go SQLite）** 既无需在 NAS 上装任何 Node 运行时，又具备极低常驻内存和十年免维护优势，会毫无疑问反超方案 A。
2. **反例二：用户长期运行环境为低内存 ARM NAS 或极看重十年“零依赖运维” → 方案 B（Go）更优**
   - Node.js 生态依赖链深、包更新快；若把 `home-ar-photo` 视为一套像家用电器一样“装完稳跑 5–10 年、尽量少碰依赖更新”的家庭基础设施，Go 标准库优先、静态单二进制、常驻仅 ~25 MB 的工程哲学在长期可靠性上胜过 Node.js。即使保留极简 Node 编译 CLI，主服务的故障面和内存足迹也被压缩到最小。
3. **反例三：照片很快突破数百上千张，且强需求“全库盲扫 + 相似连拍去重” → 方案 C（Python）更优**
   - PRD 已明确用户两周就用满 100 张额度，按此增速，一年即可达数百上千张！若家庭成员拒绝在扫码前“先点进某个相册再扫”，而要求随时拿任意一本纸质相册直接扫，则**两阶段视觉检索**很快会从“远期优化”变成“硬需求”。
   - 同时，PRD 第五节提到后续可能扩展“相似连拍、不同裁剪的去重”。在这两条主线上，Python（`pillow-heif` + `imagehash` + OpenCV/ONNX 轻量检索）的研发效率与生态完备度远胜 Node.js 和 Go。若团队接受 Docker 型 FPK（解决 Python C 扩展跨架构打包痛点），方案 C（或“Go/Node 主网关 + Python 视觉/媒体 Worker”）将比纯 Node.js 更具演进弹性。
4. **反例四：维护者本身就是资深 Java 后端，且 NAS 内存充裕（≥ 8 GB x86）→ 方案 D（Java）具备条件可行性**
   - 本报告基于家庭 NAS 轻量化原则将方案 D 排在末位，但这隐含了“维护者对各语言无强偏科”的假设。如果实际长期迭代维护者极度熟悉 Java 17 + Spring Boot 3.x，且对 TypeScript/Go 后端陌生、NAS 为 8 GB 以上 x86 主机并已稳定运行 Docker，那么用熟悉语言快速交付高质量多用户权限系统、配合 Docker 型 FPK 封装（内嵌 FFmpeg 与 Node 编译 CLI）依然是务实选择——代价是接受更高的内存占用与多运行时体积，而非不可行。

---

## 8. 需要用户裁定的事项

以下仅列出**真正会改变技术选型与一期架构**的 5 个关键问题，请用户补充或裁定：

1. **目标飞牛 NAS 硬件与系统基线**：当前飞牛 NAS 的 CPU 型号/架构（x86 还是 ARM）、内存大小、当前 fnOS 系统版本（是否已升至 `1.2.0401+`）及是否已启用 Docker？
2. **手机远程/局域网访问方式**：家人手机平时主要在**家里局域网**还是**外出经由 FN Connect / 自有 HTTPS 域名**访问飞牛？是否接受在局域网为 NAS 配可信 HTTPS（或优先走 FN Connect）以满足浏览器相机安全上下文？
3. **扫码范围体验预期（决定是否前置两阶段检索）**：当打印照片超过 100 张后，家人扫码时是否接受**“先选一下相册/年份夹再扫”**（一期可纯靠 MindAR 分包稳定落地），还是必须做到**“打开扫一扫不选相册直接全库识别”**？
4. **Live Photo 采集的备选接受度**：若实机验证（V3）发现 iPhone Safari 无法一步导入 Live Photo，且飞牛相册备份也丢失修改后的封面帧，您是否愿意为一期引入一个**轻量自用 Swift iOS 导入 App**（需要 Apple 开发者账号 99 美元/年才能长期免重签），还是优先接受“系统相册先转存/快捷指令辅助”或“只从飞牛相册流程 B 导入”？
5. **维护者语言偏好与运维取向**：本项目后续主要由 AI 协同开发还是您亲自深度维护？在 **TypeScript（前后端统一）、Go（极致轻量单二进制）、Python（视觉检索强）、Java（企业级工程栈）** 中，您更偏好或更熟悉哪一种？

---

## 9. 资料与出处

- **评估日期**：2026-11-27（Asia/Shanghai）
- **评估模型**：Gemini 4 Neon（本报告结论均由项目锁定源码、既有验证记录及官方文档交叉支撑）
- **项目内部一手材料（均已逐一核读）**：
  - [REVIEW_BRIEF.md](../../../photo-ar-poc/docs/technical-selection/REVIEW_BRIEF.md)
  - [PRD.md](../../../photo-ar-poc/docs/PRD.md)（v0.1，2026-11-27）
  - [README.md](../../../photo-ar-poc/README.md)、[HANDOFF.md](../../../photo-ar-poc/docs/HANDOFF.md)、[DEVELOPMENT_NOTES.md](../../../photo-ar-poc/docs/DEVELOPMENT_NOTES.md)
  - [VALIDATION.md](../../../photo-ar-poc/docs/VALIDATION.md)、[PHONE_PRINT_VALIDATION.md](../../../photo-ar-poc/docs/PHONE_PRINT_VALIDATION.md)、[validation-evidence.json](../../../photo-ar-poc/docs/validation-evidence.json)
  - [package.json](../../../photo-ar-poc/package.json)、[package-lock.json](../../../photo-ar-poc/package-lock.json)、[.npmrc](../../../photo-ar-poc/.npmrc)、[vite.config.js](../../../photo-ar-poc/vite.config.js)
  - 现有源码：[compiler.js](../../../photo-ar-poc/src/compiler.js)、[ar-session.js](../../../photo-ar-poc/src/ar-session.js)、[ar-view.js](../../../photo-ar-poc/src/ar-view.js)、[engine.js](../../../photo-ar-poc/src/engine.js)、[main.js](../../../photo-ar-poc/src/main.js)、[camera.js](../../../photo-ar-poc/src/camera.js)、[playback.js](../../../photo-ar-poc/src/playback.js)、[video-texture.js](../../../photo-ar-poc/src/video-texture.js)、[media.js](../../../photo-ar-poc/src/media.js)
  - 锁定依赖源码核查：`node_modules/mind-ar`（v1.2.5）下 `compiler-base.js`、`offline-compiler.js`、`controller.js`、`controller.worker.js`、`matching/matcher.js`、`matching/matching.js`、`tracker/tracker.js`、`detector/detector.js`、`detector/kernels/cpu/binomialFilter.js`、`image-list.js`、`tracker/extract-utils.js`。
- **官方在线资料与出处**：
  - 飞牛 fnOS 开发者文档（框架、运行时、权限、统一网关、Native/Docker 示例、开放 API 基座要求 fnOS ≥ `1.2.0401` / App ≥ `1.34.0`）：
    - https://developer.fnnas.com/docs/core-concepts/framework/
    - https://developer.fnnas.com/docs/core-concepts/runtime/
    - https://developer.fnnas.com/docs/core-concepts/gateway-registration/
    - https://developer.fnnas.com/docs/examples/native/
    - https://developer.fnnas.com/docs/examples/docker/
    - https://developer.fnnas.com/api/overview/
    - 官方文档公开镜像参考：`https://github.com/ckcoding/fnnas-docs`
  - MindAR 官方仓库与发布记录（最新 npm/release 版本 `1.2.5`）：https://github.com/hiukim/mind-ar-js
  - Three.js 官方文档（本项目锁定 `0.160.1`）：https://threejs.org/docs/
  - Apple PhotoKit 官方文档（`PHAssetResource`、`PHAssetResourceType`、`PHImageManager`、`PHLivePhotoEditingContext`）：https://developer.apple.com/documentation/photos/phassetresource
  - WebKit 官方仓库与安全上下文/文件选择器实现参考（`WKFileUploadPanel.mm`、`getUserMedia` Secure Context）：https://github.com/WebKit/WebKit
  - FFmpeg 官方文档与 7.0 发布说明（HEIF/AVIF tiled still image 支持及 `displaymatrix` 旋转处理）：https://ffmpeg.org/documentation.html
  - `sharp` 官方仓库与预编译二进制 HEIC 专利限制说明：https://github.com/lovell/sharp
- **资料核查缺口说明**：
  - 本次评估在沙箱环境中无法直接拉取 `https://developer.fnnas.com/llms-full.txt` 全量原始文本，主要通过检索官方文档页面与社区同步镜像核对具体配置与接口定义。
  - 因此，以下细节仍须在目标设备上结合最新官方包体做最终核验（已全部纳入第 6 节最小验证清单）：① 目标飞牛 NAS 实机当前内置运行时完整清单与路径；② Docker 型 FPK 挂载动态授权目录的实际限制；③ 飞牛最新系统是否新开放了尚未被检索收录的飞牛相册官方 API；④ 飞牛 App 内嵌 `WKWebView` 对 `getUserMedia` 和 WebGL 的实机表现。
