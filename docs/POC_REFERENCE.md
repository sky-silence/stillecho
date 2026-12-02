# PoC 验证与资料来源

原型项目为 `~/MyProjects/photo-ar-poc`。接续日期为 2026-11-27，PoC HEAD 为 `23c6480a1b0d568fea8837ed9ae7f0912b8e023b`，并保留当时的工作区改动。产品需求以本项目 [PRD](PRD.md) 为维护入口。

## 已有验证

- `IMG_0676` 的独立 JPG 与原配对 MOV 在 iPhone 12 Pro、iOS 26.3.1、Safari 扫屏测试中正常播放，用户另确认覆膜打印件可识别。
- `IMG_0660.MOV` 在 4.62 秒时显示的截图可被 iPhone Safari 识别并正常播放原视频。4.62 秒为截图时点，原片约 27.987 秒。
- 详细现场反馈见 [真机与素材记录](../../photo-ar-poc/docs/PHONE_PRINT_VALIDATION.md)，自动化与故障路径见 [验证记录](../../photo-ar-poc/docs/VALIDATION.md)。

## 源码入口

- [原型 README](../../photo-ar-poc/README.md)
- [实现约定](../../photo-ar-poc/docs/DEVELOPMENT_NOTES.md)
- [目标编译](../../photo-ar-poc/src/compiler.js)
- [扫描会话](../../photo-ar-poc/src/ar-session.js)
- [AR 渲染](../../photo-ar-poc/src/ar-view.js)
- [测试目录](../../photo-ar-poc/tests)
- [依赖声明](../../photo-ar-poc/package.json) 与 [锁文件](../../photo-ar-poc/package-lock.json)

现有实现使用 MindAR 1.2.5、Three.js 0.160.1 等，以 PoC 锁文件为准。正式产品需要继续验证 NAS 集成、FPK、完整 Live Photo 导入和多目标规模。具体能力在技术裁定后按需复用。

## 评估报告接续

Claude 和 Gemini 报告按原始字节从 PoC 接续，报告标题中的 `home-ar-photo` 为历史工作名。相对源码路径、示例网关名、分支及提交信息仍指报告评估时的 PoC，Gemini 中的 `file://` 引用也指向旧目录。阅读本机证据时可使用上方源码入口。

| 文件 | 原始 SHA-256 |
| --- | --- |
| `claude-evaluation.md` | `f3735fc50e0d3441a6f19ff6c09e7bf58d25da0567c2398eb18d9f83b6a7e760` |
| `gemini-evaluation.md` | `278001a9913c1bc789c86f609403b24c84e6624b69e4eabfc386b3926cecf248` |

报告中的性能数值、方案假设和建议由各作者提供。整理后的复核与待裁定事项见 [技术选型综合评估](technical-selection/TECHNICAL_SELECTION_EVALUATION.md)。

## 私人测试资料

私人素材与派生测试数据继续在原素材目录和 PoC 的 `.local/` 保存，本地证书继续在 PoC 的 `.certs/` 保存。正式目录以产品文档及后续正式实现为中心。
