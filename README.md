# 映忆 StillEcho

面向个人与家庭长期生活记录的自托管 AR 照片应用，覆盖婚姻、共同经历、日常和孩子成长。用户将照片与 Live Photo 或视频关联，打印后通过手机扫描照片观看对应动态内容，素材与映射保存到自有飞牛 NAS。

## 当前阶段

一期功能与使用流程已经整理。主服务为 Go，网页端为 TypeScript。首个切片 SE-001 面向本机，验证一对 JPG 和 MP4 保存后，重启服务仍可打开记录并扫码播放。家庭成员共用同一台飞牛 NAS，各自使用不同账号，正式飞牛入口按一期后续任务验证。

## 文档入口

- [产品需求与一期流程图](docs/PRD.md)
- [技术选型综合评估](docs/technical-selection/TECHNICAL_SELECTION_EVALUATION.md)
- [一期架构与领域模型](docs/design/phase-1-architecture.md)
- [首个研发任务规格](domain-model/tasks/SE-001/task-spec.md)
- [SE-001 详细设计与复核关注点](docs/design/SE-001-local-ar-roundtrip.md)
- [F08 批量打印登记的本机设计与验收](domain-model/tasks/F08/progress.md)
- [Claude 原始评估](docs/technical-selection/claude-evaluation.md)
- [Gemini 原始评估](docs/technical-selection/gemini-evaluation.md)
- [独立评估说明](docs/technical-selection/REVIEW_BRIEF.md)
- [Claude 与 Gemini 评估话术](docs/technical-selection/REVIEW_PROMPTS.md)
- [PoC 验证与资料来源](docs/POC_REFERENCE.md)
- [项目交接](docs/HANDOFF.md)

## 工作目录

正式项目为 `~/MyProjects/stillecho`，维护产品需求、技术决策和后续正式实现。原型 `~/MyProjects/photo-ar-poc` 用于测试和参考，保留已有源码、依赖与验证记录。

## SE-001 本机运行

在项目目录使用已准备的 Go 1.27.4 和 Homebrew Node 构建。`npm ci` 按 `web/.npmrc` 跳过依赖安装脚本。

```sh
export PATH="/opt/homebrew/bin:$PATH"
npm --prefix web ci
npm --prefix web run build
mkdir -p .local/bin
env GOTOOLCHAIN=local CGO_ENABLED=0 \
  GOCACHE="$PWD/.local/go-cache" GOMODCACHE="$PWD/.local/go-mod-cache" \
  .local/toolchains/go1.27.4/bin/go build -o .local/bin/stillecho ./cmd/stillecho
.local/bin/stillecho -listen 127.0.0.1:8090 -data-dir .local/data -web-dir web/dist
```

用本机 Chrome 打开 `http://127.0.0.1:8090`，选取已配好的 JPG 与 MP4，准备并保存。重开记录后可点击「开始扫描」。本机开发数据保存在 `.local/data`，Playwright 使用独立测试数据。

打印多张照片后，在「我的照片」里勾选对应的待登记照片，点击该区域的「登记已打印」。每张照片下方会显示处理结果，点击「重试失败项」可继续处理未确认的照片。打开单张照片后也可在「重温一刻」中登记。

构建完成后，可运行 `npm --prefix web test` 验证网页单元测试，并运行 `npm --prefix web run test:browser` 触发 Chrome 的重启闭环验收。Go 验证使用同一工具链和缓存执行 `go test ./...`。

## fnOS E1 原生测试包

测试包面向 PVE VM 100 上的 fnOS `1.2.1102`（`x86_64`）。已交付的 E1 冻结网页与当前 F08 工作区分别构建；设备升级请使用[设备验收台账](docs/validation/iphone-fnos-acceptance-plan.md)列出的 FPK 和 SHA-256。构建当前工作区版本时，在本机准备好上述网页依赖和 `.local/toolchains/fnpack-1.3.3/fnpack` 后，从项目目录运行 `bash packaging/fnos/build.sh`。

包名为 `stillecho-test`，使用 `/app/stillecho-test/` 与 `${TRIM_APPDEST}/app.sock`，包内业务数据写入 `${TRIM_PKGVAR}/library`。网页与 API 通过飞牛统一网关访问。[设备验收计划](docs/validation/iphone-fnos-acceptance-plan.md)

后续原生 FPK 项目可参考 [fnOS App 开发手册](docs/fnos-app-development-handbook.md)，其中分别标注了本机回归、真机已验证和待验事项。

验收文档中的 `.local/` 链接指向测试机保存的证据和构建产物。公开测试素材和来源位于 [web/tests/fixtures](web/tests/fixtures/SOURCE.md)。
