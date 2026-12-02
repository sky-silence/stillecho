# fnOS E1 原生测试包

测试目标为 PVE VM 100、x86_64、fnOS 1.2.1102。包名为 `stillecho-test`，版本为 `0.1.0-3`，网页入口为 `/app/stillecho-test/`。最低系统版本按本次目标填写，目标设备的安装与运行结果由现场验收记录确认。

## 本机构建

在项目根目录运行以下命令。`build.sh` 使用已有 Go 1.27.4、网页依赖及 fnpack 1.3.3，每次新建独立构建目录。

```sh
PYTHONDONTWRITEBYTECODE=1 python3 -m unittest discover -s packaging/fnos/tests -v
bash packaging/fnos/build.sh
```

生成文件位于 `.local/fnos-build/build-XXXXXXXX/`，名称为 `stillecho-test-0.1.0-3-linux-amd64.fpk`。同目录有 `.sha256`、`verification.json`、`go-build-info.txt`，构建后的 `package/app/build-info.json` 保存源码清单及汇总 SHA-256。项目当前没有 Git 基线，源码指纹用于对应实际打包输入。工具链路径可通过 `GO_BIN` 和 `FNPACK_BIN` 覆盖。

Linux 可执行文件使用 `GOARCH=amd64`、`GOAMD64=v1`、`CGO_ENABLED=0`。构建脚本检查包内 ELF64 AMD64 与动态解释器字段、网页 Worker、网关声明、最低系统版本及脚本执行权限，并核对 manifest 中的 checksum 是否等于内嵌 app.tgz 的 MD5。fnpack 的失败信息可能伴随零退出码，因此脚本还检查独立目录中实际生成的 FPK。

fnpack 使用 `--nosign` 本地调试选项。此包适用于本次设备调试安装。应用图标来自 fnpack 1.3.3 官方原生脚手架的默认占位图片。[fnpack 文档](https://developer.fnnas.com/docs/cli/fnpack/)

## 运行位置

| 内容 | 路径 |
| --- | --- |
| Go 可执行文件 | `${TRIM_APPDEST}/bin/stillecho` |
| 网页产物 | `${TRIM_APPDEST}/web` |
| 网关 Socket | `${TRIM_APPDEST}/app.sock` |
| 外部 HTTPS Origin 配置 | `${TRIM_APPDEST}/external-origin` |
| 独立测试资料库 | `${TRIM_PKGVAR}/library` |
| 启停锁、进程标识和日志 | `${TRIM_PKGVAR}/lifecycle.lock`、`app.pid`、`app.log` |

生命周期脚本按包用户运行，使用 `umask 077`。资料库目录权限为 `0700`，Socket 为后端创建的 `0600`。`TRIM_SYS_MACHINE_ID` 由 fnOS 注入后直接传给后端。包以系统统一网关提供入口。[应用环境变量](https://developer.fnnas.com/docs/core-concepts/environment-variables)、[统一网关](https://developer.fnnas.com/docs/core-concepts/gateway-registration)

本次部署配置 `app/external-origin` 固定为 `https://192.168.31.30:5667`。启动脚本将文件内容作为单个 `-fnos-origin` 参数交给 Go，配置缺失或为空时拒绝新启动。文件采用普通文本，由 Go 验证 HTTPS Origin 的格式。调整部署地址时需更新此文件并重启应用；升级包会带入该版本的配置值。本机回环入口使用原有启动参数。

启停由 Linux 的 `flock` 串行控制。状态与停止操作会核对 PID、`/proc` 中的进程启动时间及可执行文件路径。停止发送 SIGTERM，30 秒后仍在处理请求则返回失败并保留进程标识，管理员可查看日志后再次停止。升级前和卸载前复用此停止流程。资料库由 fnOS 的数据目录生命周期管理。

## 现场首轮核对

1. 在应用中心选择手动安装此 FPK，记录系统是否接受未签名调试包、安装版本和启动状态。
2. 检查包用户、`${TRIM_APPDEST}` 的写权限、`flock`、`TRIM_SYS_MACHINE_ID` 是否可用，以及 `app.sock` 的所有者和 `0600` 权限。核对实际网关进程能否连接该 Socket。
3. 打开系统同源路径 `/app/stillecho-test/`，记录实际转发的路径与 Host、资源和 Worker 请求状态。真实登录身份、A/B 权限、媒体 Range 及可信 HTTPS 按设备验收计划继续。

本机生命周期测试覆盖缺失身份、过期 PID 与非法 PID 的拒绝路径。macOS 测试夹具替换了独立调用中的 `flock`，Linux 上的并发启停、`/proc` 状态与应用中心行为需要现场验证。
