# 映忆 StillEcho 设备验收计划

2026-11-29，用户已确认按计划执行，当前核对 E0。基线是已签收的 [SE-001 本机闭环](../../domain-model/tasks/SE-001/progress.md)。本轮拟验证 **fnOS 上能装、两名成员能分别使用、iPhone 能扫描真实目标并播放对应视频**。设备验证沿用单条已配对 JPG／MP4，从设备端入口保存、试扫、登记和重开。

## 一 范围与顺序

建议用一个独立的**原生测试 FPK**承接这三项。手机优先在家庭局域网内用 **Safari 打开同一个可信 HTTPS 网关入口**。这样 iPhone 读到的是 NAS 上的实际记录，账号也是飞牛已验证的真实会话。飞牛 App 内入口若作为交付方式，再加一轮同等相机与播放核对。测试包形态属于本轮建议，正式发布形态仍依据设备结果确定。

| 阶段 | 工作 | 完成条件 |
| --- | --- | --- |
| E0 设备基线 | 确认目标 NAS、硬件架构、fnOS／飞牛 App 版本、iPhone 型号与 iOS 版本、可用 HTTPS 地址、两个账号及测试数据位置。 | 记录实际值及采用的入口，核对该设备可用的网关和本地安装方式。 |
| E1 接入准备 | 按同一业务基线准备测试 FPK、可信网关身份适配与应用前缀回归。 | 测试包与设备架构匹配，本机回环回归仍通过，包与构建指纹可追溯。 |
| E2 安装与账号入口 | 在目标 NAS 安装测试包，分别以 A、B 登录同一测试入口。 | 安装成功，页面与静态资源可达，两人均能以各自会话进入。 |
| E3 真实记录、实扫与重启 | A 在 iPhone Safari 保存公开夹具，B 独立保存一条记录。完成双账号隔离、授权媒体、屏幕图与打印件扫描，再停启测试应用并复扫。 | 身份和记录隔离有效，对准真实目标后能播放对应视频，旧记录、素材、归属和登记状态在应用重启后有效。 |

本轮双账号验收覆盖飞牛身份与**本人记录隔离**。应用内共享、飞牛个人目录授权、飞牛相册和直接 Live Photo 导入按各自功能准备后独立验收。若将来源目录纳入同一轮，另补飞牛文件授权与 `trim.file.checkUserACL` 的前置及用例。当前浏览器路径使用静音测试视频，音轨与声音交互作为单独验收项。[一期架构](../design/phase-1-architecture.md)、[素材说明](../../web/tests/fixtures/SOURCE.md)、[飞牛文件 ACL](https://developer.fnnas.com/api/authorization/file-acl)

## 二 开始验收前的接入准备

SE-001 的本机入口监听回环 TCP，按回环 HTTP 的 Host／Origin 校验，成员缺省为 `local-dev`。E1 的 fnOS 入口单独监听 Unix Socket。它使用 `TRIM_SYS_MACHINE_ID` 和网关注入的 `X-Trim-Userid` 派生成员 ID，身份缺失或无效返回 `401`。原版 `0.1.0-1` 与诊断版 `0.1.0-2` 按转发 Host 推断外部 HTTPS 端口；VM 100 的实测差异与修复复测见本文末尾。[Go 启动](../../cmd/stillecho/main.go)、[网关身份与入口](../../internal/httpapi/gateway.go)

- 构建目标 Linux 架构的 Go 可执行文件和同版网页产物。测试包用独立包名与数据目录，以 fnOS 提供的包目录变量定位配置、Socket、日志和运行数据。验收证据记录包版本、SHA-256、构建架构及 Go／前端基线。
- 按目标版本的统一网关契约注册应用路径与 `app.sock`。适配网页资源、Worker、API 和媒体在同一应用前缀下的访问。测试入口只经可信网关，Go 在此入口将已验证的 fnOS 账号映射为稳定的 StillEcho 成员 ID，缺少有效身份即拒绝业务请求。应用按记录归属分别授权列表、详情、登记与媒体。
- 核对已有 HTTPS 地址在 iPhone Safari 中证书可信、页面为安全上下文。先验收 HTTPS 与登录态可达，再请求相机。目标设备或版本不支持拟定方案时先记录限制，由用户确定变更后的执行路径。

fnOS 统一网关的路径、Socket 与身份 Header 以 2026-11-29 取得的官方全文快照交叉核对，实际可用性以 E0 记录及目标设备为准。网关负责会话校验，StillEcho 负责记录权限。手机相机依赖安全上下文。[飞牛统一网关](https://developer.fnnas.com/docs/core-concepts/gateway-registration)、[原生应用示例](https://developer.fnnas.com/docs/examples/native)、[应用环境变量](https://developer.fnnas.com/docs/core-concepts/environment-variables)、[W3C 相机接口](https://www.w3.org/TR/mediacapture-streams/#navigator-interface-extensions)

## 三 现场用例与通过标准

### fnOS 安装与启停

| 用例 | 操作 | 通过标准 |
| --- | --- | --- |
| FN-01 安装与运行 | 管理员在目标 NAS 的应用中心手动安装已校验的测试 `.fpk`，打开应用入口。记录包版本、NAS 版本、可见状态和 `${TRIM_PKGVAR}/app.log`。 | 安装完成，应用状态正常，网关可连接权限为 `0600` 的 `app.sock`，静态页与资源成功载入，服务以专用包用户访问独立数据目录。 |
| FN-02 网关与媒体 | 保存测试记录后，从实际 HTTPS 入口打开记录。核对网关前缀下的 API 和 `cover`／`target`／`video`，对有效视频做一次授权 Range 读取。 | 同源页面和 Worker 可用，应用资源路径正确，授权视频 Range 返回 `206` 及正确 `Content-Range` 和字节。 |
| FN-03 停启恢复 | A、B 保存记录且 iPhone 完成试扫后，从应用中心停止并启动测试应用。分别用原会话或重新登录查看。 | 运行状态能正常切换，原记录 ID、成员归属、登记时间及三件素材哈希一致，原照片可重新扫码播放。 |

### 真实双账号

A 为安装管理员，B 为普通成员，用两个相互独立的登录环境访问同一个应用地址。A、B 各用可区分的公开测试封面保存一条记录，记录测试代号及双方的记录 ID。

| 用例 | 操作 | 通过标准 |
| --- | --- | --- |
| ID-01 入口身份 | 未登录时打开应用入口，再各自用 A、B 登录。如果系统引导至登录页，核对返回后的应用入口和可见内容。 | 未登录时无法取得业务数据。A、B 各自进入应用，同时得到稳定且不同的成员身份。 |
| ID-02 私有记录与媒体 | A、B 各保存一条未登记记录，先通过对方已知的测试记录 ID 检查详情、登记、三类媒体和视频 Range。另用未登录会话检查同一资源地址，最后各自登记本人记录。 | 本人列表及资源正确，已登录的跨账号请求按应用约定返回 `404`。未登录和跨账号访问均无法取得素材。交叉登记后，两条记录仍是未登记，随后本人登记成功。 |
| ID-03 会话切换 | 在同一浏览器退出 A 后登录 B，再切回 A。若退出前正在扫描，观察返回应用时的相机和旧画面。应用停启后再核对两名成员。 | 账号切换后显示当前账号的记录，旧会话的私人记录与媒体无法继续通过新的请求获取。重新登录及应用停启后原归属一致。 |

### iPhone Safari 真机

主样本使用公开的 `target.jpg` 与 `two-colors.mp4`，视频先洋红后青色。屏幕目标和打印件用同一最终 JPG 构图。旧 PoC 的扫屏与覆膜成功记录用于对照，正式设备结果用本次包与入口重新记录。[PoC 手机记录](../POC_REFERENCE.md)、[测试素材来源](../../web/tests/fixtures/SOURCE.md)

| 用例 | 操作 | 通过标准 |
| --- | --- | --- |
| IOS-01 相机与新建 | 在 iPhone Safari 通过可信 HTTPS 登录，以 A 从手机文件选择公开 JPG／MP4，保存后关闭页面并重新打开该记录。允许使用后置相机。 | 记录可在手机实际保存并重开，能进入后置相机取景，扫码加载已保存的目标包与视频。 |
| IOS-02 照片识别与播放 | 先用屏幕显示同图作为排查基线，再对准同图打印件。建议各试扫三次，记录从完整对准到识别和开始播放的时间。完整观看两段颜色，稍微移动手机检查贴合。 | 屏幕和打印件均可重复识别，对应视频两段画面都可在照片上看见。记录黑屏、卡顿、失配和实际时间，性能阈值待实测后讨论。 |
| IOS-03 相机生命周期 | 移开目标再对准，点击停止后再次开始。扫描中切到后台再返回。若首次拒绝相机，恢复授权后再试。 | 移开时暂停，重新对准时恢复播放，停止或进入后台后相机释放。再次开始可恢复取景与播放，权限拒绝有可恢复反馈。 |
| IOS-04 重启复扫 | 确认 A 已登记该记录，执行 FN-03 后，在 Safari 新打开原记录，对准同一打印件。 | 仍是原记录及原媒体，登记状态有效，实际识别并播放对应视频。 |

若暂时没有打印件，可先记录屏幕结果，打印件用例保持待验。设备版本、HTTPS 入口与实体相机结果分别记录，避免用 PoC 或桌面合成相机结果代替手机验收。

## 四 现场记录与确认

每条用例记录执行时间、设备和 App／系统版本、包版本与 SHA-256、入口、成员 A／B、测试记录 ID、实际结果和关联证据。安装证据保存应用中心状态与脱敏启动日志。隔离证据保存会话标识代号、HTTP 状态和记录归属。iPhone 保存一次实拍或录屏，能对应屏幕／打印目标、两段颜色、目标移开和相机停止。证据使用公开夹具与账号代号，保留状态码和报错，省去凭据与会话信息。

用户已确认按 E0→E3 依次推进，采用 **原生测试 FPK、可信 HTTPS 的 Safari 路径、双账号本人记录隔离**。用户负责目标设备上的账号登录和实体相机、打印件等现场动作，涉及用户操作时逐步核对。助手负责测试包准备、回归、日志与验收台账。设备或入口条件有变化时先记录并调整计划。

## 五 E0 核对记录

| 项目 | 当前证据与状态 |
| --- | --- |
| 目标 NAS、架构与版本 | 2026-11-29 用户确认 PVE VM 100、`x86_64`、fnOS `1.2.1102`。 |
| 常用局域网管理地址 | 用户确认 `192.168.31.30`。 |
| IP 地址上的 HTTPS | 从 Mac 对 `https://192.168.31.30:5667/` 做标准证书校验时，TLS 服务返回证书，但 `curl` 报 `unable to get local issuer certificate`，未取得 HTTP 响应。随后只读检查证书，主题与签发者均显示 `fnOS`，SAN 只列 `DNS:fnOS`，与访问用的 IP 不匹配。[飞牛端口文档](https://help.fnnas.com/articles/v1/settings/port-customization) |
| iPhone Safari | 用户确认地址为 `https://192.168.31.30:5667`。Safari 显示「此连接非私人连接」，手动点击「访问此网站」后到达飞牛登录页。该结果证明登录页可达，可信 HTTPS 核对未通过。[Safari 告警截图](../../.local/evidence/device-acceptance-e0-20261129/ios-safari-ip-warning.png) |
| 飞牛证书列表 | 2026-11-30 用户现场确认只列出系统自签证书 `fnOS`，备用域名为 `fnOS`，界面显示有效期至 2027-02-15。[证书列表截图](../../.local/evidence/device-acceptance-e0-20261129/fnos-certificate-list-20261130.png) |
| FN Connect | 2026-11-30 用户确认未启用，开关保持原样。[飞牛远程访问说明](https://help.fnnas.com/articles/v1/access/how-access) |
| 原型根证书复用 | 2026-11-30 用户在 iPhone 证书信任设置中确认没有 `Photo AR Local Development CA`，未改动设置。现有 iPhone 信任不能用于这条测试链路。[PoC 真机记录](../../../photo-ar-poc/docs/PHONE_PRINT_VALIDATION.md#真实-iphone-扫电脑屏幕) |
| 备用证书路线 | HomeGate 的已定设计将会话 Cookie 作用域设为家庭主域名，独立的飞牛子域接入需先核对会话边界。专用临时测试 CA 可以为 `192.168.31.30` 签发包含该 IP SAN 的服务端证书，沿用局域网入口。该路线需用户确认，iPhone 信任和飞牛 HTTPS 证书绑定按步骤分别确认。[HomeGate 作用域决策](../../../../homelab/homegate/DECISIONS.md)、[Apple 证书信任说明](https://support.apple.com/zh-cn/102390) |
| 地址栏探测 | 用户希望保持证书配置原样，先检查当前入口的 Safari 能力。地址栏输入脚本后，画面停留在百度搜索页，Safari 提示「无法运行脚本」。这次未取得飞牛页面的安全上下文或相机 API 结果。[拦截提示截图](../../.local/evidence/device-acceptance-e0-20261129/ios-safari-address-probe-blocked.png) |
| iPhone 机型与系统 | 2026-12-01 用户确认手机已连接。Mac Safari「开发」菜单截图中，设备名称显示为 iPhone 12，系统为 iOS `26.3.1`。 |
| 登录页能力实测 | 2026-12-01，Mac Safari 远程检查 iPhone 上的飞牛登录页。控制台返回 `location.origin === "https://192.168.31.30:5667"`、`window.isSecureContext === true`、`typeof navigator.mediaDevices?.getUserMedia === "function"`。相机授权、取景和无证书告警的可信 HTTPS 入口仍待验证。[真机控制台截图](../../.local/evidence/device-acceptance-e0-20261129/ios-safari-context-20261201.png) |
| 保存接口能力实测 | 2026-12-01，同一飞牛登录页返回 `typeof window.crypto?.randomUUID === "function"`。Safari 提供生成提交标识的接口，实际保存待应用安装后验证。[真机控制台截图](../../.local/evidence/device-acceptance-e0-20261129/ios-safari-randomuuid-20261201.png) |
| iPhone 可信 HTTPS 入口 | 2026-12-02，用户确认在 iPhone Safari 新开的无痕标签页访问 `https://192.168.31.30:5667/`，直接到达飞牛登录页，无证书警告。此项通过。StillEcho 首页和相机取景另行验收。 |
| 本机证书准备 | 2026-12-01 用户同意在 Mac 生成独立测试 CA 与服务端证书。根证书名为 `StillEcho E0 Test CA 2026-12`，SHA-256 指纹为 `26:83:81:D5:6A:99:41:BE:8A:6A:1D:0C:CB:24:CE:D4:06:35:86:F8:61:33:1C:63:55:3D:F8:14:F9:16:8A:87`。服务端证书 SAN 为 `IP:192.168.31.30`，有效至北京时间 2026-12-31 22:53:52。OpenSSL 严格证书链与 IP 校验、本机 TLS 1.3 握手和私钥配对均通过。证书材料保存在项目的 `.local/tls/e0-20261201/`，NAS 绑定和客户端信任待单独确认。 |

## 六 E2 现场记录

2026-12-01，飞牛应用中心已打开「手动安装」窗口，当前选中「存储空间 1」，显示 160.46 GB 可用，并提供「从电脑上传」入口。上传前已复算冻结包 `0.1.0-1` 的 SHA-256，与 E1 交付记录一致。[手动安装窗口](../../.local/evidence/device-acceptance-e2-20261201/fnos-manual-install.png)

上传后，应用中心显示「安装中」，已识别应用名称「映忆 StillEcho 测试版」，截图时进度为 0%。[安装中截图](../../.local/evidence/device-acceptance-e2-20261201/fnos-installing.png)

随后「已安装」列表出现该应用，卡片显示「打开」，确认手动安装成功。卡片未显示版本号；下一步从管理员会话打开应用，核对首页是否载入。[已安装卡片](../../.local/evidence/device-acceptance-e2-20261201/fnos-installed.png)

管理员从应用卡片打开后，窗口标题为「映忆 StillEcho 测试版」，内容区空白。首页载入待排查。Mac 对 `https://192.168.31.30:5667/app/stillecho-test/` 发起匿名 GET，跳过自签证书校验后收到 HTTP `200`、`text/plain; charset=utf-8`、13 字节，正文为 `invalid token`。管理员通过桌面启动时的入口文档和脚本响应尚待从该会话的网络面板核对。[白屏截图](../../.local/evidence/device-acceptance-e2-20261201/fnos-desktop-blank.png)

管理员会话的网络面板显示，`stillecho-test/` 的响应正文是 StillEcho 首页 HTML。页面引用的入口脚本 `index-Dqoki5NZ.js` 与样式 `index-Cv3vDVJr.css` 文件名均与冻结包吻合，两条资源请求都标红。截图未显示资源状态码、响应类型或正文，失败原因待从脚本请求核实。[首页和资源请求截图](../../.local/evidence/device-acceptance-e2-20261201/fnos-index-html-assets-failed.png)

管理员浏览器请求入口 JS 的 URL 使用 HTTP、端口 `5666`、路径 `/app/stillecho-test/assets/index-Dqoki5NZ.js`。响应为 `403 Forbidden`、`application/json; charset=utf-8`、`Content-Length: 86`，Response 面板显示空白。冻结包的 `INVALID_ORIGIN` 错误状态、类型与 86 字节长度均与所见一致；具体错误码尚未经响应正文确认。下一项是在 Mac 从 HTTPS `5667` 进入飞牛桌面后再打开同一应用，核对首页。此项仅记录脱敏字段。

Mac Chrome 打开 `https://192.168.31.30:5667/` 时显示「您的连接不是私密连接」，停在证书警告页。现场读取端口提供的证书，主体与签发者均为 `fnOS`，有效期至 2027-02-15，SAN 仅含 `DNS:fnOS`，缺少当前访问的 IP。可信 HTTPS 仍待解决，经 HTTPS 登录后的桌面入口和静态资源结果待测。[Mac 证书警告截图](../../.local/evidence/device-acceptance-e2-20261201/mac-https-5667-warning.png)

2026-12-01，用户在飞牛 VM 控制台读取 `192.168.31.30:5667` 当前系统证书的 SHA-256 指纹，和 Mac 端先前读数逐字节一致，均为 `5A:3F:1D:F2:CA:DD:70:B3:19:26:6F:97:8F:89:F6:17:BC:1B:E1:F8:27:5A:12:65:E3:6F:66:D9:E5:C7:C4:64`。新测试证书的导入、服务绑定与客户端信任待验。[飞牛控制台指纹](../../.local/evidence/device-acceptance-e2-20261201/fnos-console-original-cert-fingerprint.png)

飞牛证书列表已显示「StillEcho 局域网测试 192.168.31.30」，签发机构为 `StillEcho E0 Test CA 2026-12`，备用域名栏为 `192.168.31.30`，到期日为 2026-12-31。导入后从 Mac 对 `192.168.31.30:5667` 发起新的 TLS 握手，返回的仍是上述 `fnOS` 系统证书。下一步查看「服务配置」中的 HTTPS 证书绑定。[测试证书导入截图](../../.local/evidence/device-acceptance-e2-20261201/fnos-test-cert-imported.png)

「服务配置」的 FTPS、WebDAV、「远程访问备用」当前都选中 `fnOS`。设备提示说明 HTTPS 访问时会匹配域名证书，缺少可用的域名证书时使用备用证书。局域网 IP 直连是否使用该设置，待仅切换「远程访问备用」后，通过新的 TLS 握手、叶证书指纹和测试 CA 对 IP 的验证确认。[设备提示](../../.local/evidence/device-acceptance-e2-20261201/fnos-https-fallback-tooltip.png)

用户将「远程访问备用」设为 `192.168.31.30` 后，飞牛提示「保存成功」。Mac 以独立 TLS 客户端新连 `192.168.31.30:5667`，显式加载本次测试 CA，TLS 1.3 严格证书链及 IP 校验通过。服务器返回的叶证书与本机签发文件逐字节一致，SHA-256 为 `D4:4F:3B:C8:F8:B6:59:A9:7F:3C:EB:EF:2E:B3:5E:C4:B7:86:51:C9:8D:DD:D6:2D:F9:DA:D4:47:82:AD:D0:52`。iPhone Safari 对新证书的信任、应用首页的 HTTPS 加载结果仍待实测。[选择备用证书](../../.local/evidence/device-acceptance-e2-20261201/fnos-https-fallback-selected.png)、[保存结果](../../.local/evidence/device-acceptance-e2-20261201/fnos-https-fallback-saved.png)

iPhone 显示「已下载描述文件」，随后用户确认描述文件已安装，并已在「证书信任设置」开启测试根证书的完全信任。2026-12-02 用户反馈「登录页，无警告」，下一项为账号 A 在该 HTTPS 会话中的登录与应用入口验证。[iPhone 下载提示](../../.local/evidence/device-acceptance-e2-20261201/ios-ca-profile-downloaded.png)

账号 A 在 iPhone Safari 的飞牛登录页面持续显示「登录中」。同期从 Mac 使用测试 CA、无 Cookie 访问同一 HTTPS 根路径，TLS 校验通过，约 0.01 秒收到 HTTP 200 HTML。手机登录请求及登录后跳转结果待查，尚未进入 StillEcho。

iPhone 飞牛登录页的 Safari 控制台显示 `Unhandled Promise Rejection: CancelledError: useRequest: the request was cancelled or superseded.`，调用栈包含 `notifySubmit`。该提示来自登录页前端，具体请求是否发出、是否收到服务端响应仍待网络记录确认。[控制台截图](../../.local/evidence/device-acceptance-e2-20261201/ios-login-cancelled-error.png)

用户随后反馈同一飞牛登录页提示「链接已断开」。当前尚无手机端对应请求的状态或连接关闭原因。下一步保持远程网页检查器打开，从一次页面重载开始观察网络记录。

保持网页检查器打开并刷新 iPhone 当前页面后，用户反馈「登录页正常」。此次刷新后尚未提交账号，待观察单次提交后的页面结果与网络状态。

iPhone 登录页的 WebSocket 指向 `wss://192.168.31.30:5667/websocket?type=main`，Origin 为同一 HTTPS 地址，检查器截图中状态为「—」，响应区持续等待。Mac 使用同一 Origin 和测试 CA，对相同端点发起一次无凭据的标准 WebSocket 握手，约 0.011 秒返回 HTTP 101，Upgrade 与 Sec-WebSocket-Accept 校验通过。此对照仅覆盖 Mac 到 NAS 的握手。iPhone 无痕会话的握手状态与登录结果尚未确认。[iPhone WebSocket 标头](../../.local/evidence/device-acceptance-e2-20261201/ios-login-websocket-headers.png)

2026-12-02，用户在 iPhone Safari 普通标签页访问同一 HTTPS 入口，确认「普通页已进桌面」。该会话可以继续核对 StillEcho 入口。是否复用了已有登录态以及无痕页转圈的原因尚未核实。

随后用户从 iPhone Safari 普通标签页的 HTTPS 飞牛桌面打开应用，反馈「HTTPS 下也白屏」。手机此轮入口文档、入口脚本的实际协议、状态和响应内容待核对。此前 HTTP 5666 脚本返回 403 的证据属于 Mac 端，尚不能归因到本次手机白屏。

iPhone 普通 Safari 网络面板确认入口 JS、CSS 均使用 HTTPS 5667 与正确应用前缀。两条请求的 Origin 都是 `https://192.168.31.30:5667`，Sec-Fetch-Site 均为 same-origin，两者均返回 403、86 字节、JSON、private/no-store 与 nosniff。该组合与冻结包网关的 INVALID_ORIGIN 响应吻合。浏览器截图未显示响应正文，也不能观察应用从 Unix Socket 收到的 Host 和 Origin，具体转发差异待确认。[JS 请求](../../.local/evidence/device-acceptance-e2-20261201/ios-https-js-403.png)、[CSS 请求](../../.local/evidence/device-acceptance-e2-20261201/ios-https-css-403.png)

对失败的 CSS 请求，Safari「预览」显示「尝试载入资源时发生错误」，未展示 403 的 JSON 正文。下一步在飞牛 VM 只读查看 Nginx 配置中与应用路径、上游 Host/Origin 转发有关的行，以检查外部地址与后端收到的地址之间可能存在的差异。

2026-12-02，VM 100 的 Nginx 主进程 PID 2547 使用 `/usr/trim/nginx/sbin/nginx`。以该路径执行只读 `-T` 查询，配置测试成功。筛选输出将 `location /app/ {` 和 `proxy_set_header Host $host;` 均定位在 `/usr/trim/nginx/conf/conf.d/trim_http_cgi.conf`，另在 `trim_open_gateway.conf` 看到 `proxy_set_header Host $http_host;`。筛选省略了块边界与转发链，尚不能确定哪项最终作用于 StillEcho 的 Socket 请求。若上游 Host 省略端口，冻结版会按 443 规范化并与浏览器 Origin 的 5667 失配。这与当前 403 相符；实际后端 Host、Origin 仍待实证。[Nginx 筛选结果](../../.local/evidence/device-acceptance-e2-20261201/fnos-nginx-host-filtered.png)

### E1 网关 403 诊断包

2026-12-02，按用户要求从已核对 SHA-256 的 E1 冻结版 79 项构建输入派生同包名的 `0.1.0-2` 诊断版。在原有鉴权完成后的 INVALID_ORIGIN 分支增加一行日志，读取 Go 请求的 `r.Host` 和全部 `Origin` 值，用带引号的转义格式记录。响应状态、正文和校验条件沿用冻结版。Go 四个包的测试、专项五个用例和 vet 通过。实际 FPK 的 7 个网页文件、生命周期脚本与原版逐字节一致，应用内归档仅 Go 程序及构建指纹有变化。[诊断 FPK](../../.local/fnos-build/build-3lZzidVI/stillecho-test-0.1.0-2-linux-amd64.fpk)、[包内容比较](../../.local/fnos-build/build-3lZzidVI/baseline-comparison.json)、[全包测试](../../.local/fnos-build/e1-diag-0.1.0-2/tests-final.log)

诊断 FPK SHA-256 为 `84fc8a81de8bebdeb9cb9dddb13117b3b35f9a33f24781f68a7cfbf4b404a05e`。待用户在应用中心手动升级，从 iPhone 普通 Safari 的同一 HTTPS 桌面重开应用一次，并查看本次复现时的日志：

```sh
sudo grep -F 'gateway_403 ' /var/apps/stillecho-test/var/app.log | tail -n 10
```

2026-12-02，VM 100 的应用日志在 `08:20:23` 连续两次记录 `gateway_403 Host="192.168.31.30" Origin=["https://192.168.31.30:5667"]`。结合 iPhone 网络面板，确认 HTTPS 入口的非默认端口在到达 StillEcho 的 Host 中已缺失。诊断版沿用 E1 校验，将无端口 Host 按 HTTPS 默认值 443 处理，与 Origin 的 5667 比较失败，返回 403。入口脚本被拒绝，首页无法渲染。诊断行仅含 Host 与 Origin，未记录路径；具体改写发生在哪个转发环节仍待独立证据。E2 首页验收仍待修复后重测。[VM 100 诊断日志截图](../../.local/evidence/device-acceptance-e2-20261201/fnos-403-host-origin-20261202.png)

### E1 修复包 0.1.0-3 · 待设备复测

本次升级沿用 `stillecho-test` 和原资料库。测试包内的 `app/external-origin` 固定为本设备的 `https://192.168.31.30:5667`。生效时，Host 主机名必须匹配；上游可以省略端口，显式提供的端口仍须匹配。写请求须带单一、匹配配置的 HTTPS Origin。UID、记录归属及同源检查继续在同一 Unix Socket 入口执行。此版本从 `0.1.0-1` 构建，不含 `0.1.0-2` 的临时 403 诊断行。

- [升级用 FPK](../../.local/fnos-build/e1-origin-fix-0.1.0-3/stillecho-test-0.1.0-3-linux-amd64.fpk)，SHA-256 为 `d63a591a6067fde3e2476742f64b89a39ae6ecce102e40616592d46e35964b50`。7 个网页文件均与 E1 字节一致；保留原生命周期、资源文件的权限，启动脚本新增受信配置读取与传参。[两包逐项比较](../../.local/fnos-build/e1-origin-fix-0.1.0-3/baseline-comparison.json)
- 本机用省略 Host 端口的网关复现旧程序入口脚本 `403`。修复版模拟同一转发行为，Chrome 验证首页 JS/CSS、真实公开夹具编译与保存、视频 Range、登记及 A/B 隔离。另在 Go 集成测试中使用实际设备地址和端口验证正确来源能保存并重读，其他域名、端口和 HTTP 来源拒绝写入。[旧版复现](../../.local/evidence/e1-origin-fix-20261202/chrome-red.log)、[修复版网关专项](../../.local/evidence/e1-origin-fix-20261202/gateway-final.log)、[Go 及竞态检查](../../.local/fnos-build/e1-origin-fix-0.1.0-3/go.log)
- 现场按顺序核对：手动升级到 `0.1.0-3`；iPhone 普通 Safari 从已登录的 HTTPS 桌面重开应用，见到「留住这一刻」；用公开 JPG + MP4 保存，重开同一记录。首页与保存两项均通过后，将版本、包哈希、实际操作和结果回填[开发手册](../fnos-app-development-handbook.md#显式配置外部-origin)。相机、打印件与真实双账号的结论按各自用例另行更新。

本机扫描回归的旧断言在重新对准合成目标后才轮询 `video.paused`。原二进制和修复二进制分别复跑两次，均出现一次超时。修复版失败 trace 中，重新对准后视频从 7.423 秒推进至 7.6568 秒并绘制了新的可见帧，夹具总长为 8 秒。测试现于重新显示目标前监听浏览器的 `playing` 事件，同时检查恢复后的可见帧时间发生变化。此改动只涉及 Playwright 验收代码。[原版对照](../../.local/evidence/e1-origin-fix-20261202/playback-baseline.log)、[首次修复版回归](../../.local/evidence/e1-origin-fix-20261202/chrome-e1.log)

以真实播放事件和可见帧时间推进判定后，相同修复二进制及包内网页的专项闭环连续两次通过，最终 E1 Chrome 全套 7/7 通过。三项 F08 兼容测试也在独立工作区网页产物上通过。[最终 E1 全套](../../.local/evidence/e1-origin-fix-20261202/chrome-final.log)、[播放专项 2/2](../../.local/evidence/e1-origin-fix-20261202/playback-events.log)、[F08 兼容测试](../../.local/evidence/e1-origin-fix-20261202/chrome-f08.log)

2026-12-02，已收到并核对 Gemini 的全量代码复核。当前 `0.1.0-3` 适合继续公开夹具的真机验收；F08 界面一致性问题进入其下一轮打包前修订。真实切号用例须单独观察页内刷新对旧预览的处理。真机结果继续按本台账记录。[复核回执与证据分级](gemini-0.1.0-3-review-20261202.md)

2026-12-02，用户确认已在 VM 100 安装 `stillecho-test 0.1.0-3`。下一项为 iPhone 普通 Safari 在同一 HTTPS 飞牛桌面重开应用，核对首页能否显示「留住这一刻」。保存和重开记录待后续验证。

2026-12-02，iPhone 12 普通 Safari 从 HTTPS 飞牛桌面打开已升级的 StillEcho，首页显示「留住这一刻」、照片封面和对应视频的文件选择控件。原白屏的首页渲染用例通过。用户反馈竖屏只能看到部分页面，截图中保留飞牛桌面侧栏且应用右侧被裁切；待用同一会话直开应用前缀核对窄屏布局。真机保存及重开记录待验。[首页现场截图](../../.local/evidence/device-acceptance-e2-20261201/ios-fnos-0.1.0-3-home-rendered.png)

用户在同一 iPhone 普通 Safari 标签页组直接打开 `https://192.168.31.30:5667/app/stillecho-test/` 后确认「直开显示完整」。后续真机保存与重开使用此入口。已准备[公开测试素材 ZIP](../../.local/evidence/device-acceptance-e2-20261201/StillEcho-test-media.zip)，内含原始 JPG 和 MP4，解压字节与测试夹具一致。

用户随后在 iPhone 相册选取一张实况照片。当前页面的封面栏得到一个 JPEG 并显示预览，视频栏仍为空，「准备并保存」不可用。本次只记录控件状态。该结果暴露的是 SE-001 手动配对入口与 PRD A1 实况照片导入之间的差距。网关首页通过、公开 JPEG/MP4 保存与重开待验、实况照片自动映射待实现，三项分别记账。

A1 的验证样本应选一张非私人 Live Photo，在系统相册中将封面改为可明显辨认的另一帧。一次选取后核对预览是否为最终打印封面、动态片段是否来自同一资产，以及保存重开后能否扫码播放。iPhone 选取或分享的交付方式和手机侧安装要求，需与用户确认。[A1 产品流程](../PRD.md#A1-实况照片)、[手机导入候选路线](../technical-selection/TECHNICAL_SELECTION_EVALUATION.md#手机-live-photo-与飞牛相册)

用户进一步明确 A2 普通视频的操作顺序。后续需用一段含片头、片中、片尾的视频先选定中间区间，分别验证从该片段选帧、从本地相册另选图片两条封面路径。每条记录保存重开后，核对封面与所选一致，扫描只播放所选区间。E1 的双文件入口覆盖成品封面与视频的配对，当前不具备应用内截取或视频选帧能力。[普通视频制作流程](../PRD.md#A2-普通视频)

### A1 优先入口：iPhone 飞牛 App 内的 StillEcho

2026-12-02，用户选定此路径为优先验证对象。飞牛 App 的「更多 → 全部应用」已列出「映忆 StillEcho 测试版」。当前已证实入口可见；下一步点开该图标，辨认页面在飞牛 App 内打开还是转到 Safari。后续用一张改过关键照片的非私人 Live Photo 验证能否一次选取并得到正确封面与配对动态资源。[移动端入口截图](../../.local/evidence/device-acceptance-e2-20261201/ios-fn-app-stillecho-entry.png)
