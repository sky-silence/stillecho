# fnOS 原生 App 开发手册

草稿，更新于 2026-12-02。本文整理 StillEcho 从 macOS 构建原生 FPK、接入统一网关并在 fnOS 上调试的已验证经验。修复包 `0.1.0-3` 已在 VM 100 安装，iPhone 从 HTTPS 飞牛桌面打开后成功渲染首页。真机保存、双账号与相机待验。[修复包构建与内容比对](../.local/fnos-build/e1-origin-fix-0.1.0-3/baseline-comparison.json)

本次设备为 PVE VM 100、Linux `x86_64`、fnOS `1.2.1102`，客户端为 iPhone 12、iOS `26.3.1`。后续项目需要重新记录自己的系统版本、架构、访问入口和运行身份。本文的 `192.168.31.30:5667` 仅表示这次测试设备。[现场台账](validation/iphone-fnos-acceptance-plan.md)

## 当前证据

| 项目 | 已确认的结果 | 后续待验 |
| --- | --- | --- |
| FPK 构建与安装 | fnpack 1.3.3 生成的未签名 x86 调试包可在目标设备手动安装，应用中心显示「已安装」和「打开」。 | 停启以及升级后既有数据保留。 |
| 网关与应用进程 | 已登录会话取得 StillEcho 的首页 HTML。应用日志记录了经网关到达的 Host 与 Origin，并进入应用的 403 分支。 | 网关连接进程、Socket 实际属主和权限、真实身份 Header 的覆盖规则。 |
| 身份与记录隔离 | 官方契约提供 `X-Trim-Userid`。本机测试覆盖设备实例与 UID 归属、A/B 权限和媒体 Range。 | fnOS 两个真实账号的保存、交叉访问、注销与重启。 |
| HTTPS | 导入含 IP SAN 的测试证书并选择「远程访问备用」后，Mac 的严格证书链、IP 与叶证书匹配验证通过。iPhone 完全信任测试 CA 后，新开的 Safari 无痕页访问登录页无告警。 | StillEcho 页面的实际相机、视频播放和打印目标识别。 |
| Origin 故障 | iPhone 发出同源 HTTPS 请求，应用收到的 Host 缺少端口，Origin 保留 `:5667`，原检查因 443 与 5667 不匹配返回 403。 | 真机保存并重新打开同一记录。 |

诊断包记录了两条相同的应用侧输入，足以定位地址比较失败。当前证据只确定了 StillEcho 收到的值，具体由哪一层代理改写仍待独立核查。[诊断日志](../.local/evidence/device-acceptance-e2-20261201/fnos-403-host-origin-20261202.png)

## 先确定部署契约

创建新 App 时，先填写目标架构、最低系统版本、包名、网关前缀、数据目录和浏览器完整 Origin，再编写启动脚本。测试包使用独立包名，后续测试升级沿用该包名，以便持续核对同一资料库。

从本项目取模板时，可以按这个顺序替换：

1. 改 `manifest` 的包名、版本和桌面入口 ID，并同步修改 UI 配置中对应的入口 ID、`gatewayPrefix` 和 `url`。[manifest](../packaging/fnos/package/manifest)、[桌面入口示例](../packaging/fnos/package/app/ui/config)
2. 为应用配置专用用户，选定 Socket 文件名，令启动参数与 UI 中的 `gatewaySocket` 一致。[包权限示例](../packaging/fnos/package/config/privilege)、[生命周期脚本](../packaging/fnos/package/cmd/main)
3. 将目标设备的浏览器 HTTPS Origin 写入部署配置；网页构建使用相对资源路径，分别验证无尾斜杠入口、动态加载的 Worker 和媒体。[部署配置示例](../packaging/fnos/package/app/external-origin)、[网页构建配置](../web/vite.config.ts)
4. 先从最终 FPK 提取网页做模拟网关回归，再用同一哈希的包做应用中心安装与真机测试。[浏览器网关用例](../web/tests/gateway.spec.ts)

| 内容 | 官方契约或本项目约定 |
| --- | --- |
| 入口配置 | `app/ui/config` 中声明 `gatewayPrefix`、`gatewaySocket` 和对应桌面入口。 |
| 网关路径 | 使用 `/app/{appname}` 或其子路径。StillEcho 使用 `/app/stillecho-test/`。 |
| Socket | `gatewaySocket` 填文件名，例如 `app.sock`。进程在 `${TRIM_APPDEST}/app.sock` 监听。 |
| 静态页、API、Worker、媒体 | 所有请求都从同一应用前缀解析，返回应用相对媒体 URL。 |
| 运行身份 | `config/privilege` 声明包用户。现场再核对进程 UID、运行目录写权限和 Socket 可达性。 |
| 业务数据 | 运行时数据写入 `${TRIM_PKGVAR}`。StillEcho 使用其下的 `library/`。 |
| 错误反馈 | 生命周期失败时，把简短错误写入 `TRIM_TEMP_LOGFILE`，完整诊断写入应用日志。 |

统一网关的入口由前缀和 Socket 决定，桌面入口配置里的 `protocol`、`port` 对统一网关路由不起作用。浏览器访问所用的协议与端口仍需要在现场检查。本次曾从 HTTP `5666` 打开桌面，随后应用资源也走 HTTP，触发 HTTPS Origin 校验。[官方统一网关](https://developer.fnnas.com/docs/core-concepts/gateway-registration)、[官方环境变量](https://developer.fnnas.com/docs/core-concepts/environment-variables)、[原生应用示例](https://developer.fnnas.com/docs/examples/native/)

以上官方契约根据 2026-11-29 获取的官方文档快照整理。换 fnOS 版本时，应再次核对原始页面，并把实际转发行为纳入设备验收。

## 显式配置外部 Origin

本次请求在浏览器与应用两端的值如下。

```text
浏览器 Origin   https://192.168.31.30:5667
应用收到 Host   192.168.31.30
应用收到 Origin https://192.168.31.30:5667
```

E1 原实现从后端 Host 推导外部 HTTPS 地址。Host 缺少端口时按 443 处理，最终拒绝了合法的同源请求。入口 HTML 可以载入，而带 Origin 的 JavaScript、CSS 请求返回 403，因此出现白屏。[iPhone 脚本请求](../.local/evidence/device-acceptance-e2-20261201/ios-https-js-403.png)、[iPhone 样式请求](../.local/evidence/device-acceptance-e2-20261201/ios-https-css-403.png)

`0.1.0-3` 将浏览器的完整 HTTPS Origin 放在打包模板的 `app/external-origin`，安装后路径为 `${TRIM_APPDEST}/external-origin`。启动脚本以纯文本读取、作为单个 `-fnos-origin` 参数传给应用。当前测试设备使用 `https://192.168.31.30:5667`。移植到其他设备时，按预定的用户访问地址生成该部署配置。真机首页已载入，写入路径待验。[启动脚本](../packaging/fnos/package/cmd/main)、[应用端实现](../internal/httpapi/external_origin.go)

新项目可以复用以下校验设计。

1. 启动时验证配置是单个合法 HTTPS Origin，只包含协议、主机和可选端口。
2. 校验应用收到的 Host 主机名与配置一致。Host 明确携带端口时，同时核对端口。网关省略端口时，由已验证的部署配置确定外部端口。
3. 对携带 Origin 的请求，按配置精确核对协议、主机和有效端口。写操作要求提供有效 Origin。GET、HEAD 的无 Origin 情形仍执行 Host 和身份检查。
4. 把缺少配置、错误配置、错误主机、错误端口、HTTP Origin、多值 Origin、缺失身份和跨账号访问加入自动化用例。
5. 模拟网关至少运行一次「外部 HTTPS 非默认端口，转发 Host 省略端口」的完整页面、编译 Worker、保存和媒体读取流程。

来源校验所需的可信值由部署端传入。测试应覆盖客户端的转发头无法改变这一配置，并保留对同源请求和跨源请求的明确结果。

本次在 Mac 回环 HTTPS 模拟网关上复现了旧版脚本 403；同样丢失 Host 端口时，修复版的入口 JS、CSS 均返回 200，公开素材编译保存、视频 Range 和模拟 A/B 权限检查通过。测试使用从交付 FPK 提取的网页资源。现场升级后，iPhone 普通 Safari 已在飞牛桌面窗口中渲染「留住这一刻」和两个文件选择框，原白屏已消失。同一台 iPhone 在飞牛桌面窗口内只能看到部分界面，普通 Safari 独立标签页直开 `/app/stillecho-test/` 时用户确认显示完整。移动端应分别验收这两个入口，保存和重开仍待验证。[iPhone 首页截图](../.local/evidence/device-acceptance-e2-20261201/ios-fnos-0.1.0-3-home-rendered.png)、[旧版失败读数](../.local/evidence/e1-origin-fix-20261202/chrome-red.log)、[修复版最终回归](../.local/evidence/e1-origin-fix-20261202/chrome-final.log)

## 身份和资料库

网关按官方契约完成登录会话验证，并提供 `X-Trim-Userid`、用户名和管理员标记。应用还要逐项执行业务授权。StillEcho 使用 `TRIM_SYS_MACHINE_ID` 与规范化 UID 派生成员身份，列表、详情、登记、媒体和 Range 都按同一归属检查。本机模拟验证已通过，真实 A/B 账号仍待验收。[官方身份 Header](https://developer.fnnas.com/docs/core-concepts/gateway-registration)、[领域模型](../domain-model/library.yaml)

Socket 信任需要结合实际运行权限验证。测试时记录应用用户、Socket 属主和 mode、网关连接方身份以及缺失身份的响应。先通过应用中心建立正常登录会话，再检查授权响应。平台的普通成员是否可以打开应用，也要用独立账号验证。

升级时记录原包与新包的 SHA-256，沿用包名和资料库位置。如要一并验证备份恢复，可在停服成功后保存资料库副本。验收时核对原记录 ID、成员归属、登记时间和三份素材哈希，并从新进程重新读取记录和媒体。当前仍待在 fnOS 上完成这组实测。

StillEcho 的停止脚本发送 SIGTERM，等待 30 秒。超时会保留进程状态并报错。Go 仍可能等待在途请求完成，现场应观察慢上传或视频读取期间的停止表现，再验证重新启动及升级。卸载时的数据处理需要结合平台选项和实际结果单独记录。[启停与运行位置](../packaging/fnos/README.md)

## 构建产物要单独核对

本次 macOS ARM64 使用 fnpack 1.3.3 打包 Linux amd64，Go 构建设置为 `GOOS=linux`、`GOARCH=amd64`、`GOAMD64=v1`、`CGO_ENABLED=0`，manifest 声明 `platform=x86`。归档内 ELF64 AMD64、执行权限和动态解释器字段均经过检查。架构变化时，要重新选择二进制目标和包声明。[构建入口](../packaging/fnos/build.sh)、[包验证实现](../packaging/fnos/verify.py)

fnpack 1.3.3 在本次测试中要求版本使用 `x.y.z[-r]`，其中 `r` 为整数。格式校验失败时曾返回零退出码。构建脚本应使用全新输出目录，同时检查实际生成的文件、有效归档、manifest 和负载。fnpack 会为 manifest 键值补空格，并生成 app.tgz 的 MD5 checksum，校验脚本需按实际格式解析。[冻结包验证](../.local/fnos-build/build-An0ooClA/verification.json)、[fnpack 文档](https://developer.fnnas.com/docs/cli/fnpack/)

每次交付保留四类材料即可。

- FPK、整包 SHA-256 和工具链版本。
- Git 提交或逐文件源码指纹。本项目目前使用 `build-info.json`。
- 解包核对结果，包含脚本权限、入口配置、网页引用、Worker 和目标架构。
- 测试命令、结果、设备版本和验收样本。

从冻结版本派生诊断包时，先用原包的输入清单重建隔离目录，再叠加诊断改动。比较新旧两层归档的文件内容和权限，可以发现并行功能混入。StillEcho 的 `0.1.0-2` 经核对只在原 403 分支增加 Host/Origin 日志，7 个网页文件与 E1 冻结版一致。[诊断包比较结果](../.local/fnos-build/build-3lZzidVI/baseline-comparison.json)

`--nosign` 是本次调试包采用的构建选项，目标设备已接受该包手动安装。正式分发时按当时的 fnpack 与应用发布要求准备签名和发布材料。[本次 fnpack 输出](../.local/fnos-build/build-An0ooClA/fnpack.log)

## HTTPS 按实际入口验收

先确定最终浏览器地址，再准备包含相应 DNS 或 IP SAN 的服务端证书。证书有效期、SAN、签发链和实际服务端返回的叶证书都要核对。使用测试 CA 时，根证书安装、完全信任以及应用 HTTPS 访问分别留证。

本次只给证书列表导入新证书后，`5667` 仍返回原来的系统证书。将「远程访问备用」设为新证书后，使用 IP 建立的新 TLS 连接返回了新证书。该作用已在 fnOS `1.2.1102` 的本次设备实测，其他版本和域名匹配路径需要重新核对。[导入后记录](validation/iphone-fnos-acceptance-plan.md#六-e2-现场记录)、[备用证书保存结果](../.local/evidence/device-acceptance-e2-20261201/fnos-https-fallback-saved.png)

iPhone 手动安装测试根证书后，还需在「设置 → 通用 → 关于本机 → 证书信任设置」启用对应根证书的完全信任。随后新开 Safari 页面检查告警。本次已验证新无痕页可无告警打开飞牛登录页，普通页可以进入桌面。无痕登录曾转圈，原因仍待确认。[Apple 手动根证书信任说明](https://support.apple.com/zh-cn/102390)、[现场台账](validation/iphone-fnos-acceptance-plan.md)

相机类 App 继续读取 `isSecureContext`、`getUserMedia` 是否存在，再通过真实用户操作请求相机、加载视频、观察后台释放与恢复。本次已确认登录页的安全上下文与 API 存在性，StillEcho 真机取景和播放仍待验收。

## 从证据定位故障

| 现象 | 先取得的证据 | 本次经验 |
| --- | --- | --- |
| 应用窗口白屏 | 入口 HTML、失败 JS/CSS 的 URL、状态、类型和正文。 | 页面文档成功时继续看资源请求。网络的 200 也可能返回网关的 `invalid token` 文本。 |
| 同源请求 403 | 浏览器 Origin 与应用实际收到的 Host/Origin。 | 临时诊断日志用 `%q` 转义，记录这两个字段即可定位端口差异。 |
| 登录一直转圈 | WebSocket URL、握手状态和页面提交前后变化。 | 长连接活动图标本身不能判定失败。Mac 对照握手曾返回 101，而 iPhone 无痕页仍等待。 |
| sudo 找不到 nginx | 当前 Nginx 进程的实际可执行路径。 | 本设备为 `/usr/trim/nginx/sbin/nginx`。配置筛选时保留所属文件和相关 location 上下文。 |
| PVE 控制台难以粘贴 | 输入行是否和目标命令逐字一致。 | noVNC 曾丢失模拟输入的 Shift，先核对命令再提交，尤其是 `-T`、引号与管道符。 |

诊断包的应用日志由启动脚本追加到 `${TRIM_PKGVAR}/app.log`。本次可用以下命令取得最近的拒绝记录，输出只包含该诊断点的 Host 与 Origin。

```sh
sudo grep -F 'gateway_403 ' /var/apps/stillecho-test/var/app.log | tail -n 10
```

网页检查器截图应避开 Cookie、Authorization、登录请求正文和完整含凭据的 URL。构建和分享材料只包含运行所需的公开配置、指纹与脱敏证据。

## 完成现场验证后更新本手册

下一轮设备验收沿用公开 JPG/MP4，保存新包版本、SHA-256 和实际时间。以下各项取得证据后，再将本手册开头的对应项目改为已验证。

- [ ] `0.1.0-3` 升级成功，进程启动时读取到预定外部 Origin。
- [ ] HTTPS 首页、CSS、入口脚本、编译 Worker 和 API 全部正常加载。
- [ ] iPhone 实际保存、关闭页面、重新打开同一记录，素材字节与记录归属正确。
- [ ] 真实账号 A/B 的详情、登记、三类媒体与 Range 交叉访问被拒绝，自己的记录可操作。
- [ ] 实际视频 Range 返回 206，Content-Range 和响应字节正确。
- [ ] 相机授权、屏幕目标与打印目标识别、播放和退出释放通过。
- [ ] 应用停止、启动或升级后，原记录、归属、登记与素材仍可读取和扫描。
- [ ] 修复版整包指纹、自动化回归、现场失败与成功证据均写回验收台账。

通过后保留已确认的环境范围和仍待验证事项。后续 App 可按部署契约、构建、HTTPS、身份、完整请求流程和升级恢复这条顺序复用，并把新版本差异继续积累到手册。[设备验收用例](validation/iphone-fnos-acceptance-plan.md#三-现场用例与通过标准)
