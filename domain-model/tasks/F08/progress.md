# F08 已保存照片的批量打印登记

**2026-11-30 本机验收通过。** 最终网页单测 29/29、桌面 Chrome 10/10，Go 四包测试、HTTP 与存储竞态检测通过。交付物为本机源码和网页构建。E1 冻结包对应 SE-001 版本。

**2026-12-01 Gemini 复核意见为本机有条件签收，无阻塞项。** 本次重构建后，F08 状态单测 12/12、Chrome 专项 3/3 通过。补验发现两种界面状态错误，涉及迟到的保存回执和重试结束后的勾选计数。首次登记时间在数据库中保持正确。[逐项核实、实测证据与总控建议](gemini-review-2026-12-01.md)

## 本机设计 · 2026-11-30

[一期 PRD 的 F08 与流程 A1](../../../docs/PRD.md)允许用户在打印后直接登记已有照片。沿用[记录模型](../../library.yaml)中的 `owner_id` 和 `registered_at_ms`。待登记指当前账号列表中 `registeredAt === null` 的已保存记录。扫码资格仍取决于素材已保存。

| 使用步骤 | 行为与依据 |
| --- | --- |
| 勾选 | 「我的照片」在每张待登记照片旁提供复选框。打开照片和勾选是两个独立操作。 |
| 登记已打印 | 提交时固定所选 ID，按勾选顺序串行调用[现有单条 PUT](../../../web/src/api.ts)。每个响应只更新对应照片及当前打开的同一条详情。 |
| 查看结果与重试 | 卡片分别显示成功或未确认，以及服务返回的错误。某一条失败后继续处理后续记录。「重试失败项」只重发未确认项，保留先前的成功结果。 |
| 刷新 | 重新读取当前账号列表，移除已登记或已不可见的勾选。切换账号后移除旧卡片和旧详情，刷新返回 `401` 时清空旧列表、勾选和预览。刷新页面后从持久化时间恢复状态，勾选与逐条操作回执只在本页保留。 |
| 重复与隔离 | [Go 登记实现](../../../internal/library/records.go)以 `owner_id` 和 `id` 定位记录，原子保留首次时间。响应丢失后仍可用同一 ID 重试。登记只修改时间，素材引用沿用现有映射。 |

本次实现选择在网页编排独立请求。各记录独立提交适合部分成功语义，服务端已具备逐条授权、幂等和持久化能力。验收使用新建的本机测试库、桌面 Chrome 和模拟网关。E1 冻结构建和现场设备进度见 [SE-001 进度](../SE-001/progress.md#e1-本机接入与测试包)。

## 实现位置

- [列表、单条详情和批量操作](../../../web/src/main.ts)、[卡片和操作栏样式](../../../web/src/style.css)。操作区以「我的照片」和「重温一刻」区分批量与单条入口。
- [批量登记状态](../../../web/src/batch-registration.ts)、[状态单测](../../../web/src/__tests__/batch-registration.test.ts)。发出请求前将勾选移入队列，重试期间保留成功项，选择集与操作回执按记录 ID 关联。
- [F08 Chrome 验收](../../../web/tests/batch-registration.spec.ts)、[素材与证据辅助函数](../../../web/tests/batch-registration.ts)。[回环服务](../../../web/tests/server.ts)和[模拟网关](../../../web/tests/gateway.ts)支持用 `STILLECHO_WEB_DIR` 指定本次测试的独立网页构建。

## 本机执行记录

以下命令从正式项目根目录运行。Go 使用项目已有工具链和依赖缓存。浏览器测试自行拉起并关停服务，在各用例的输出目录创建 SQLite 和素材。

```sh
export PATH="/opt/homebrew/bin:$PATH"
export GOTOOLCHAIN=local
export GOCACHE="$PWD/.local/go-cache"
export GOMODCACHE="$PWD/.local/go-mod-cache"
go_bin="$PWD/.local/toolchains/go1.27.4/bin/go"
evidence="$PWD/.local/evidence/f08-20261130"

"$go_bin" test -count=1 -v ./...
"$go_bin" vet ./...
"$go_bin" test -count=1 -race ./internal/httpapi ./internal/library
CGO_ENABLED=0 "$go_bin" build -o "$evidence/stillecho" ./cmd/stillecho
npm --prefix web test
npm --prefix web run build
STILLECHO_BIN="$evidence/stillecho" npm --prefix web run test:browser -- \
  --output="$evidence/chrome-final"
```

首次在沙箱执行 Go 全套时，系统禁止测试监听回环端口和临时 Unix Socket。允许本机测试监听后，同样的全套命令通过。首次功能红灯使用旧网页成功保存三条记录，在「我的照片」中找不到批量按钮。新版的状态单测覆盖提交快照、只重试失败项、拒绝缺失首次时间的回执，以及列表刷新时恢复已落库的登记。[Go 沙箱日志](../../../.local/evidence/f08-20261130/go-test.log)、[Go 全包复跑](../../../.local/evidence/f08-20261130/go-verified.log)、[go vet](../../../.local/evidence/f08-20261130/go-vet.log)、[旧网页红灯](../../../.local/evidence/f08-browser-20261130/red-chrome.log)、[选择语义红灯](../../../.local/evidence/f08-20261130/batch-selection-red.log)、[选择语义绿灯](../../../.local/evidence/f08-20261130/batch-selection-green.log)

## F08 本机验收结果

专项使用公开的 JPG 和 MP4，通过网页真实编译并保存第一张照片，再用真实上传接口创建其余独立记录。下列故障由 Playwright 注入，成功写入、读取、重启和权限判断均经过 Go 和 SQLite。

| 场景 | 最终观测 |
| --- | --- |
| 多选、单条、素材复用 | 从三条待登记记录中选两条，两张卡分别显示成功，第三条继续待登记。通过原单条按钮登记第三条。网页登记阶段三次写请求均为 PUT。重复登记前后首次时间相同，Go 进程从 PID `44835` 换为 `44949`，重开页面的列表与停服前记录一致。三套共九个素材文件哈希一致。[成功与重启 JSON](../../../.local/evidence/f08-20261130/chrome-final/batch-registration-F08-多选成功后刷新与重启保留登记，素材字节及首次登记时间保持/batch-registration.json) |
| 部分成功、两种失败、只重试失败项 | 第一条正常提交，第二条在写入前收到 `503`，第三条 Go 已返回 `200` 后网页收到截断的 JSON。页面显示一条成功、两条未确认，均附逐条结果。重试后请求次数依次为 `1 / 2 / 2`，最终三条已登记。第三条首次响应、重试后列表和停服库均为 `2026-11-30T09:22:22.615Z`。[逐条时间及请求次数](../../../.local/evidence/f08-20261130/chrome-final/batch-registration-F08-部分失败与成功后丢响应保留逐条结果，只重试失败项并保留首次时间/batch-registration.json)、[重试前画面](../../../.local/evidence/f08-20261130/chrome-final/batch-registration-F08-部分失败与成功后丢响应保留逐条结果，只重试失败项并保留首次时间/partial-results.png) |
| 账号与刷新 | 在模拟 HTTPS 网关中，A 勾选两条后切到 B，服务逐条拒绝，A 的首次时间仍为空。恢复 A 后重试两条成功，B 的记录仍待登记。同页刷新切 B 时移除 A 的卡片、待登记勾选和旧详情。注销后刷新实际收到 `401`，可见记录和勾选均为零。重新登录 B 后只看到 B 的待登记记录，默认未勾选。[账号与刷新 JSON](../../../.local/evidence/f08-20261130/chrome-final/batch-registration-F08-模拟网关当前账号批量登记，切换账号后旧选择逐条拒绝且记录隔离/batch-registration.json) |

第一轮截图暴露了当前打开的照片登记成功后详情仍提示可稍后登记。补验也发现登录失效后同页刷新会保留旧卡片。两处均由新增断言复现，修正后通过相同路径。[两处红灯](../../../.local/evidence/f08-browser-20261130/ui-regression-red.log)、[401 后的页面](../../../.local/evidence/f08-20261130/chrome-final/batch-registration-F08-模拟网关当前账号批量登记，切换账号后旧选择逐条拒绝且记录隔离/session-expired.png)

停服后还用以下命令以只读方式抽查三个专项数据库，核对首次时间、未登记记录的空值和每条记录的三份素材引用。[SQLite 核对日志](../../../.local/evidence/f08-20261130/sqlite-final.log)

```sh
for db in .local/evidence/f08-20261130/chrome-final/batch-*/*/library.sqlite3; do
  sqlite3 -readonly -header -column "file:$db?immutable=1" \
    'SELECT id, strftime("%Y-%m-%dT%H:%M:%fZ", registered_at_ms/1000.0, "unixepoch") AS registered_utc, (SELECT count(*) FROM record_files WHERE record_id=records.id) AS media_count FROM records ORDER BY created_at_ms,id;'
done
```

## 最终回归与总控交接

- 网页单测 29/29，通过 TypeScript 检查和 Vite 生产构建。构建仍提示 MindAR 依赖的浏览器兼容处理和引擎分块较大。[网页单测](../../../.local/evidence/f08-20261130/web-unit-final.log)、[生产构建](../../../.local/evidence/f08-20261130/web-build-final.log)
- 最终 Chrome 套件 10/10，用时 4.2 分钟。含以上 3 项 F08 和原有 7 项，覆盖模拟网关身份和媒体 Range、丢响应保存重试、换封面、无效素材修正、重启后真实匹配与两段视频渲染、单条登记及复制到新数据根后的再次扫码。[最终全量日志](../../../.local/evidence/f08-20261130/chrome-final.log)、[浏览器运行产物](../../../.local/evidence/f08-20261130/chrome-final/)
- Go 四包测试及 `go vet` 通过，HTTP 和存储竞态检查通过。登记定向断言覆盖 8 路并发同一首次时间、无权登记后原记录仍未登记、停服重开时间保留。[Go 全量明细](../../../.local/evidence/f08-20261130/go-verified.log)、[竞态检测](../../../.local/evidence/f08-20261130/go-race.log)
- 另以桌面 Chrome 的 390 × 844 视口读取同一份构建，使用内存夹具验证两张卡片可勾选，部分失败原因可读，可点击重试。页面可视宽度和滚动宽度均为 390 px。[尺寸与操作记录](../../../.local/evidence/f08-20261130/review-mobile-390/review-mobile-390.json)、[窄视口截图](../../../.local/evidence/f08-20261130/review-mobile-390/library-partial-results-390.png)
- E1 `0.1.0-1` FPK 的 SHA-256 为 `ab96d7062930ccd22fc73d5a8ac2c91aa28da3d01b4b1a75bd113c0c2b2208c1`。下列命令分别在本轮改动前后执行，冻结包所在构建目录及 E1 原证据目录的 162 个文件全部匹配。[原测试包](../../../.local/fnos-build/build-An0ooClA/stillecho-test-0.1.0-1-linux-amd64.fpk)、[本轮基线指纹](../../../.local/evidence/f08-20261130/e1-before.sha256)、[逐文件复核](../../../.local/evidence/f08-20261130/e1-preserved.log)

```sh
find .local/fnos-build/build-An0ooClA .local/evidence/e1-fnos-20261130 \
  -type f -exec shasum -a 256 {} + > "$evidence/e1-before.sha256"
shasum -a 256 -c "$evidence/e1-before.sha256" > "$evidence/e1-preserved.log"
```

本轮无待裁定的 PRD 语义。总控可续做 [E0 的 Safari 入口核对、E2 的安装与双账号入口及 E3 的实扫与重启](../../../docs/validation/iphone-fnos-acceptance-plan.md)。E2、E3 继续使用原测试包验收 SE-001。后续如需在设备验收 F08，再授权构建包含本次网页的新版本。
