# SE-001 详细设计 · 保存一张 AR 照片并重启后扫码

版本 v0.3，2026-11-29。Gemini 二轮复核确认可以进入实现，本版收口实施与验收细节。用户已确认 SE-001 的开发范围。

上游依据为[任务规格](../../domain-model/tasks/SE-001/task-spec.md)、[一期架构](phase-1-architecture.md)和[一期 PRD](../PRD.md) 的 F07、F08、F10。

## 1. 用户流程和验收边界

用户在本机网页选取一张已经配好视频的 JPG，网页显示封面和视频预览。用户开始准备，网页编译该封面并保存成一条 AR 记录。重新加载页面或重启 Go 服务后，用户从列表进入该记录，点击开始扫描。相机对准相同的屏幕图或打印件时，应用播放对应视频。已保存的记录可以先用屏幕试扫，打印后再点登记。

首个本机验收优先使用本机 Google Chrome，沿用 PoC 的 Playwright 浏览器入口。测试通过合成摄像头输入固定图像，实际运行 WebGL 渲染、MindAR 识别和 Three.js 视频贴合。SE-001 的运行范围为回环本机模式。iPhone 真机、飞牛双账号、聚合 Live Photo、裁剪、复数目标、批量登记、重复图片复用和定期备份由各自的一期任务验收。手机导入方式与最终编译位置继续沿用技术评估中的待验证状态。

## 2. 进程、工程与身份

| 部分 | 设计 |
| --- | --- |
| 网页 | `web/src/` 使用 TypeScript。MindAR 1.2.5、Three.js 0.160.1 和 TensorFlow.js 4.16.0 沿用 PoC 基线。前端构建和真实浏览器测试参考 PoC 的 Vite 8.3.7 与 Playwright 1.65.0。开发依赖在实现开始时入锁文件。 |
| Go 入口 | `cmd/stillecho/` 读取 `listen`、`data-dir` 和 `web-dir` 配置。默认回环入口为 `127.0.0.1:8090`，应用数据和 `web/dist` 独立配置。Go 同源提供网页与 API。 |
| Go HTTP | `internal/httpapi/` 负责请求解析、错误映射、身份注入和媒体 HTTP 响应。记录接口只接收服务器提供的当前成员。 |
| 数据与目标包 | `internal/library/` 管理文件发布、SQLite 操作及应用内记录，`internal/mindtarget/` 校验 MindAR 锁定格式。SQLite 驱动拟用 `modernc.org/sqlite` v1.63.0，实际 Go 构建及连接设置在实现时做冒烟验证。 |
| 测试 | Go 逻辑用临时目录和真实 SQLite 验证，HTTP 用 `httptest` 及本机运行进程验证。TypeScript 单元测试覆盖状态和过期回调，`web/tests/` 负责真实浏览器。 |

本切片开发身份是由启动入口注入的固定成员 ID `local-dev`。启动只绑定回环地址，所有请求的 Host 必须是绑定的回环 IP 或 `localhost`，端口以实际绑定值为准。写请求带有 `Origin` 时，其协议、主机和端口必须与当前入口一致，无 `Origin` 的本机 CLI 可使用同一 HTTP 契约。Host 或 Origin 校验失败返回 `403 INVALID_ORIGIN`。应用不接受客户端指定的成员，两账号测试通过服务端测试代码注入主体。

## 3. 数据模型和文件布局

一个配置根目录对应一个正在运行的服务进程。启动先对 `library.lock` 取得内核非阻塞排他锁 `flock(LOCK_EX | LOCK_NB)`，再访问数据库和素材。锁随文件描述符关闭或进程结束释放，锁文件保留。后启动实例抢锁失败时非零退出，数据库与素材目录保持原样。根目录使用本机文件系统，暂存与记录目录位于同一文件系统。

```text
<data-dir>/
  library.lock
  library.sqlite3
  staging/<服务端生成的上传尝试 ID>/
  records/<记录 ID>/cover.jpg
  records/<记录 ID>/video.mp4
  records/<记录 ID>/target.mind
  quarantine/
```

| 表 | 字段与约束 |
| --- | --- |
| `records` | `id` 为 32 位小写十六进制随机 ID。保存 `owner_id`、`idempotency_key`、`request_fingerprint`、`width`、`height`、`engine_version`、`target_format_version`、`created_at_ms` 与可空 `registered_at_ms`。唯一约束为 `(owner_id, idempotency_key)`。 |
| `record_files` | 主键为 `(record_id, role)`，`record_id` 外键指向记录，`role` 取 `cover`、`video` 或 `target`。保存应用相对路径、`size_bytes`、小写十六进制 `sha256` 和 `content_type`。路径由服务决定。 |

用 `PRAGMA user_version` 记录数据库版本，首次初始化在单一事务中创建上述表及版本 `1`。库使用 WAL，通过 `modernc.org/sqlite` 的 DSN `_pragma` 将 `foreign_keys=ON`、`busy_timeout=5000` 与 `synchronous=FULL` 应用到每条物理连接。在写入路径对保留的 `sql.Conn` 显式执行 `BEGIN IMMEDIATE`，事务内所有 SQL 使用这条连接。SE-001 每条记录始终有三份文件，三个文件行与主记录同一事务提交。时间存储为 UTC Unix 毫秒，HTTP 返回 UTC ISO 8601 文本。[SQLite 事务](https://www.sqlite.org/lang_transaction.html)、[SQLite WAL](https://www.sqlite.org/wal.html)、[锁定驱动连接配置](https://pkg.go.dev/modernc.org/sqlite@v1.63.0#Driver.Open)

## 4. 导入、幂等和恢复

### 4.1 输入验证

| 输入 | 验证 |
| --- | --- |
| `cover` | 一个 JPEG，大小上限 16 MiB，检查真实图像类型与图像头，编码像素上限 5000 万。保存提交的 JPEG 字节，客户端文件名仅用于提交前展示。 |
| `video` | 一个适合浏览器播放的 MP4，大小上限 128 MiB。服务端有界读取 ISO BMFF `ftyp`，核对盒长与实际负载及一个允许的 MP4 brand（首批覆盖 `isom`、`iso2`、`mp41`、`mp42`、`avc1`、`M4V `）。网页提交前读取媒体信息。最终解码与渲染由 Chrome 验收证明。 |
| `target` | 一个 `.mind`，大小上限 4 MiB。读取前核对协议、长度与实际数据，由受限 MessagePack 解析检查结构。 |
| `metadata` | JSON，最多 4 KiB。固定包含 `width`、`height`、`engineVersion`、`targetFormatVersion`，前两项为规范化后 `1` 到 `1024` 范围内的整数，后两项固定为 `"1.2.5"` 和 `2`。 |

multipart 四个字段各一次，允许任意顺序，拒绝未知和多余字段，请求总大小上限 149 MiB。流式接收并按接收字节数检查大小，同时计算三份文件 SHA-256。整个接收过程在数据库事务之外。大小预算用于本机切片，后续利用真实素材校准。

浏览器从当前选择的同一个 JPEG 文件解码，按显示方向将长边等比缩至最多 `1024` 像素，作为 MindAR 编译输入。`width` 和 `height` 描述编译图。浏览器的显示方向与缩放结果可能不同于 JPEG 内部的编码宽高，服务器校验 `.mind` 与 `metadata` 一致。文件哈希记录提交来源和文件真值，最终识别关联仍通过实际扫码验证。

`.mind` v2 顶层 `dataList` 必须恰有一项，`targetImage.width/height` 与元数据相同。跟踪层须符合锁定引擎的 `trackingData` 结构，`data` 是 MessagePack 二进制序列，长度等于该层宽高乘积。匹配层须包含受限的 `matchingData` 点与簇树。簇树根的 `centerPointIndex` 可以为 `null`，子节点接受合法的非负数值或十进制数字字符串，索引必须落在对应点数组内。校验器在容器分配前检查声明长度和剩余负载，限制递归深度、总节点以及合法标量域。网页加载目标前再检查内容类型、大小和格式，调用 MindAR 后确认返回的目标数与尺寸。兼容验收以锁定浏览器编译器实际生成的目标包为准。[PoC 源码索引](../POC_REFERENCE.md)、[MindAR 1.2.5 编译格式](https://github.com/hiukim/mind-ar-js/blob/v1.2.5/src/image-target/compiler-base.js)、[MindAR 1.2.5 簇树源码](https://github.com/hiukim/mind-ar-js/blob/v1.2.5/src/image-target/matching/hierarchical-clustering.js)

### 4.2 提交顺序

1. 客户端为当前已准备成套文件生成 UUID 幂等键，并保留原目标字节。请求失败可用这个键重试，换了任一文件就开始新的准备与提交。
2. 服务器分配尝试 ID，接收并校验数据，将三份文件写入独立 `staging` 目录。同步文件及暂存目录。请求指纹取下列固定 JSON 数组紧凑编码后的 UTF-8 SHA-256。`["se001-v1", coverSHA256, videoSHA256, targetSHA256, width, height, engineVersion, targetFormatVersion]`。文件哈希用服务器计算的小写十六进制字符串，整数用十进制。客户端文件名、multipart 顺序与边界不进入指纹。
3. 进入发布阶段后使用独立于 `r.Context()` 的服务端操作上下文，允许客户端断开后完成发布。在同一 SQLite 连接开启短 `BEGIN IMMEDIATE` 写事务，以 `(owner_id, idempotency_key)` 查询提交。同指纹返回已有记录 `200`，异指纹返回 `409`，两条分支都先结束事务与当前暂存。写锁等待、文件同步和写入受服务端收尾管理，进入 `COMMIT` 前检查预算。启动 `COMMIT` 后在该连接同步等结果，不受请求取消或前序短超时中断。
4. 新提交创建记录 ID，将完整暂存目录原子重命名到 `records/<id>`。同步 `records` 和 `staging` 父目录，再插入记录和三份文件引用并提交事务。`COMMIT` 成功后记录可见，响应为 `201`。

| 提交出口 | HTTP 结果与目录处理 |
| --- | --- |
| 上传中断、校验失败、写锁超时或命中既有幂等记录 | 关闭本次文件，结束已开启的事务，回收本次尚未发布的 `staging/<attempt>`。正常重试、冲突或校验失败不增加 `quarantine/`。 |
| `COMMIT` 尚未调用，文件已重命名且能确认事务已回滚 | 返回 `500 STORAGE_ERROR`。只回收当前请求独占、可确认未提交的新目录。处理失败时保留原位并报告。 |
| `COMMIT` 返回成功 | 保留正式目录，首次返回 `201`。发送响应失败后，同键同内容的新请求仍可返回 `200` 与该记录。 |
| `COMMIT` 返回错误且无法确定提交结果，或无法确认事务已结束 | 返回 `500 STORAGE_ERROR`，正式目录留在原位。普通查询查无记录或看到另一条记录都不触发本次正式目录搬移。后续重试用正常的 `BEGIN IMMEDIATE` 路径重新判定。已提交且同指纹返回 `200`，已提交且异指纹返回 `409`，查无记录时按首次提交处理。 |

每条出口确认事务结束后才能归还连接。回滚使用独立的短收尾上下文，即使发布预算已经到期也应执行。`COMMIT` 返回错误时在原连接尝试回滚，提交是否生效仍按上表处理。无法确认事务状态时，通过 `Conn.Raw` 返回 `driver.ErrBadConn`，由 `database/sql` 丢弃底层连接。故障测试验收下一次写事务可用。[Go `database/sql` 连接语义](https://pkg.go.dev/database/sql#Conn.Raw)

### 4.3 重启、损坏与迁移

启动持锁后校验数据库。已有库以 `mode=rw` 打开，核对 `user_version`、所需表结构和索引、`PRAGMA quick_check` 与 `PRAGMA foreign_key_check`。仅正式记录区与隔离区均为空且无遗留 SQLite WAL 或 journal 数据时，才允许创建缺失的数据库或初始化 `user_version=0` 且 schema 为空的库。不满足初始化条件、数据库损坏或检查失败时，启动报错，数据库与素材原样保留。

通过库检查后，回收应用生成且从未发布的遗留暂存目录。扫描 `records/` 中符合应用命名的目录，对照 `records` 和 `record_files` 的实际引用。没有引用的正式目录原位保留，并记录待核查的 ID。可读数据库仍可能是遗漏 WAL 后或恢复出的旧快照，`quick_check` 无法证明此时留在目录中的正式素材可以移动。引用缺失或大小不符的文件在读取时返回 `MEDIA_UNAVAILABLE`，记录及剩余文件留待修复。恢复验收重新计算完整哈希。[SQLite WAL 文件的持久性](https://www.sqlite.org/wal.html#the_wal_file)

正常关停先停止受理请求，等在途发布与数据库读取收尾，再执行 `PRAGMA wal_checkpoint(TRUNCATE)`，要求 `busy == 0`、`log >= 0` 且 `checkpointed == log`。关闭连接后确认 WAL 为空或已消失，最终释放根目录锁。任一检查失败即禁止仅复制主库。A8 使用通过该检查的停服副本，复制主库与已提交素材到另一根目录，再验证记录及真实识别播放。物理断电属于独立测试。[SQLite 检查点返回值](https://www.sqlite.org/pragma.html#pragma_wal_checkpoint)、[SQLite 备份](https://www.sqlite.org/backup.html)

## 5. HTTP 契约

下表的 `/api/v1/...` 表示应用内路由。响应中的媒体引用是 `api/v1/records/{id}/{role}` 形式的相对 URL，无前导斜杠、协议或主机名。前端以带尾部 `/` 的应用部署入口作为统一基准解析 API 和资源 URL，详情页面的地址变化不改变解析基准。

| 方法与路径 | 成功响应 |
| --- | --- |
| `POST /api/v1/records` | `multipart/form-data` 按第 4 节传四个字段。`Idempotency-Key` 必须唯一提供一次，值为 1–128 字节的可见 ASCII。缺失、重复或非法时，在接收素材前返回 `400 INVALID_REQUEST`。新建返回 `201`，同键同指纹返回 `200`，响应体同详情。 |
| `GET /api/v1/records` | `200`，`{"items":[记录, ...]}`，按创建时间及 ID 倒序，只展示当前成员可访问记录。 |
| `GET /api/v1/records/{id}` | `200`，单条记录。 |
| `PUT /api/v1/records/{id}/registration` | 空请求体。按当前成员及记录 ID 更新 `registered_at_ms = COALESCE(registered_at_ms, 当前时间)`，返回 `200` 和更新后的记录。重复登记保留原时间。 |
| `GET` 或 `HEAD /api/v1/records/{id}/{cover,video,target}` | 授权后按指定角色提供文件。`cover` 为 `image/jpeg`，`video` 为 `video/mp4`，`target` 为 `application/octet-stream`。视频完整 `GET` 返回 `200`，合法 Range 返回 `206`，不可满足的 Range 返回 `416`。`HEAD` 提供对应响应头。 |

记录 JSON 字段为 `id`、`width`、`height`、`engineVersion`、`targetFormatVersion`、`createdAt`、`registeredAt`、`media`。`media` 下含 `cover`、`video`、`target` 三个字符串 URL。`registeredAt` 初始为 `null`。媒体 `GET` 和 `HEAD` 先按记录 ID 与当前成员校验授权，读完元数据便释放 SQLite 查询和连接。授权后先打开文件并校验实际大小，文件缺失或大小不符统一返回 `500 MEDIA_UNAVAILABLE`，文件有效时再处理 Range。媒体和记录详情设置 `Cache-Control: private, no-store`。无权访问与记录不存在均返回 `404`，包括视频 Range。

错误响应形如 `{"error":{"code":"INVALID_MIND","message":"识别目标文件无法读取，请重新准备。"}}`。格式错误请求用 `400 INVALID_REQUEST`，超限用 `413 PAYLOAD_TOO_LARGE`，文件或目标校验失败用 `422 INVALID_COVER / INVALID_VIDEO / INVALID_MIND`，同键不同指纹用 `409 IDEMPOTENCY_CONFLICT`，无权访问或记录不存在用 `404 RECORD_NOT_FOUND`，底层存储和已提交文件问题用 `500 STORAGE_ERROR / MEDIA_UNAVAILABLE`。任意请求的 Host 校验失败或写请求的 Origin 校验失败均用 `403 INVALID_ORIGIN`。Origin 与该请求已通过检查的 Host 及 HTTP 协议比对。服务日志可以包含记录 ID 和失败阶段，省去素材路径和私人文件名。

## 6. 网页状态与扫码生命周期

| 状态 | 允许的动作和退出条件 |
| --- | --- |
| 选取与预览 | 两个文件都有效后启用准备。封面或视频变化时丢弃上次配对与幂等键，取消或忽略旧编译结果。 |
| 编译与保存 | 展示进度，保留 PoC 的 90 秒编译超时和 Worker 清理。保存请求在途时锁定文件输入。网络或服务失败后，在当前页复用原文件、原 `.mind` 字节及原幂等键重试，跳过编译。`200` 与 `201` 均进入已保存态。更换输入后使用新的准备结果与键。 |
| 记录已保存 | 立即可从详情开始扫描。用户回到记录列表时用服务端数据恢复，记录后的扫码路径无需本地文件和编译 Worker。 |
| 扫码准备 | 点击开始后读取目标、加载视频元数据和取得相机。给当前会话分配取消句柄，状态切换后忽略旧会话回调。目标无效、404、视频解码失败或相机拒绝时恢复到可重试状态。 |
| 寻找与播放 | 单目标索引固定为 `0`。空白画面保持寻找，找到目标时贴合播放，目标丢失时暂停并保留位置，重新找到时继续。验证版默认静音、内联播放，已播完的视频在下次重新找到目标时从头播放。设备禁止播放时显示可点击的播放操作。 |
| 停止与清理 | 允许重复停止。停止、页面隐藏、离开页面或初始化失败时停止摄像头轨道，取消处理，释放 Worker、视频纹理和 Blob URL。若相机在取消后才授权，立即停止迟到的流。 |

复用 PoC `compiler.js`、`ar-session.js`、`camera.js`、`ar-view.js`、`video-texture.js` 与 `playback.js` 的行为测试。正式记录的扫码从受控 HTTP 下载地址取 `.mind` 和视频。源码迁为 TypeScript 时优先保留相机启停、迟到回调和视频纹理修复，复用现有模块边界。[PoC 源码与验证记录](../POC_REFERENCE.md)

## 7. 验收矩阵

测试夹具放在测试目录，保留封面来源说明。A1 采用两段视觉标记差异明显的测试 MP4，颜色区别于合成摄像头背景与参考图。`web/dist` 不包含测试素材或自动演示入口。Playwright 只替换摄像头输入及增加测试观测，匹配、跟踪、解码和渲染使用真实链路。

### A1 连续验收步骤

1. 通过网页文件选择输入 JPG 与测试 MP4，实际执行 MindAR 编译，并由网页发出创建请求得到 `201`。记录返回的 ID 和落盘三件套的 SHA-256，封面与视频哈希与上传文件匹配。只核验 API 的测试不能代替这一步。
2. 关闭旧浏览器上下文，等待旧 Go 进程确认退出。使用同一数据根目录重新启动 Go，创建无共享存储的浏览器上下文，从列表进入同一记录并点击开始扫描。
3. 观察网页实际请求 `api/v1/records/{id}/target`，核对网络响应为 `200`、`private, no-store` 且目标哈希与保存时一致。视频 `currentSrc` 必须是该记录的授权视频 URL，`200` 或 `206` 的响应字节与原夹具匹配。新 Go 进程的请求记录交叉核对目标和视频实际到达，浏览器确认响应不来自 Service Worker。
4. 观察应用统一的编译执行入口，重启后的扫描阶段调用次数为零。测试可在该入口设置失败探针，并记录扫描阶段的 Worker 数量用于诊断。识别使用真实的 MindAR 目标载入和跟踪，封面预览正常读取封面文件。
5. 让相机输入切换为实际参考图，验证 MindAR 返回有效姿态及目标索引 `0`。观察视频有效尺寸、解码帧和播放时间，并验证投影视频平面的内侧区域在不同视频时段出现与夹具对应的两种非透明颜色。像素从实际 WebGL 渲染完成后的同一 JavaScript 任务中读取绘制缓冲区。测试读回与实际渲染共用同一个画布和帧，避免页面合成把下层相机画面算作 AR 输出。

像素验证以实际 framebuffer 为准，不将元素截图作为图层独立性的证据。[Playwright 元素截图](https://playwright.dev/docs/api/class-locator#locator-screenshot)、[WebGL 绘制缓冲区](https://registry.khronos.org/webgl/specs/latest/1.0/#5.2)

| 编号 | 验收场景 | 必须观察到的结果 |
| --- | --- | --- |
| A1 | 保存、重启并扫码 | 按上方五步在同一条端到端测试中完成。重启后用同一记录的目标包与视频验证真实匹配和逐帧渲染。 |
| A2 | 寻找、丢失与恢复 | 空白相机输入无有效姿态，视频暂停，AR 缓冲区透明。对准参考图后贴合渲染。移开时暂停且图层隐藏，重新对准会恢复播放和画面。 |
| A3 | 安全重试 | 同键同内容顺序及并发提交只生成一个 ID，首次 `201`、重放 `200`。异内容并发为一条 `201`、一条 `409`。客户端进入发布阶段后断开，或提交完成后丢响应，网页重试用同一字节与键、跳过编译，并正确接受 `200`。正常重放与冲突不遗留暂存或增加隔离目录。 |
| A4 | 输入与中断 | 拒绝缺失或非法幂等键、伪造类型、超限、非法 `.mind` 与中断的上传，无可查询半成品。覆盖真实 `isom`、`mp42` 样本，验证常规 `413`／`422` 后暂存回到基线，以及旧一轮编译完成后不能提交给新封面。 |
| A5 | 崩溃与恢复 | 模拟文件发布后提交前的退出、提交后进程退出，以及 `COMMIT` 已生效但调用侧报错。确认正式目录原位保留，已提交记录用同键重试返回 `200` 且三件文件哈希匹配。模拟事务状态不明，验证坏连接被丢弃且下一笔仍能写。缺库、损坏库、旧库或缺 WAL 样本均保持正式目录原位。第二实例拒绝启动，首实例强杀后可重新持锁。验证各物理连接设置与 `BEGIN IMMEDIATE` 写锁行为。 |
| A6 | 登记与读取权限 | 登记前可试扫，重复和并发登记保留首次时间，重启后状态仍在。第二成员的列表、详情与媒体访问正确隔离。媒体引用以应用入口解析，包含 `GET` 与 `HEAD` 的无效 Host、写请求的无效 Origin 统一拒绝。 |
| A7 | 视频响应和释放 | 授权后合法 Range 返回 `206` 与精确 `Content-Range` 和字节范围，不可满足范围返回 `416`。文件缺失或截断时，完整响应与 Range 均返回 `500 MEDIA_UNAVAILABLE`。相机拒绝、迟到授权、加载失败和反复启停时能恢复控件并释放资源。 |
| A8 | 换根目录 | 检查点成功且连接关闭后复制主库及已提交素材。换根目录恢复所有媒体哈希与登记状态，用同一参考图触发视频播放。检查点连续受阻的场景须阻止仅复制主库。 |

## 8. 复核关注点

1. Go 事务与文件发布之间任一时点退出，是否只留下可恢复的记录或孤立文件。提交结果不明时是否会误删媒体。
2. 并发、响应丢失及更换文件时，幂等请求和前端状态是否可能产生重复或错误配对。
3. MindAR 格式检查是否兼容现有浏览器编译产物，非法长度、索引和过期回调是否停在明确错误处。
4. 授权检查是否覆盖每一个文件响应、Range 和路径解析，恢复是否需要原数据目录或原网关。
5. 本机端到端验收能否区分素材已持久化、目标真正识别和视频真实渲染。
