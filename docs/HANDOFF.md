# StillEcho 项目交接

## 已确认的名称与目录

应用名为「映忆 / StillEcho」，正式目录为 `~/MyProjects/stillecho`。原型 `~/MyProjects/photo-ar-poc` 用于测试参考。

## 会话分工

- **映忆 StillEcho｜总控**负责统筹阶段、待确认事项、进度及验收证据。技术选型、设计、开发与专项测试按需要由对应会话完成，结果回到总控汇总。
- 启动专项时明确范围、输入、交付物和验证标准，并由总控提供模型、推理深度及理由的选择建议。新会话按用户默认配置启动，用户明确指定模型时按指定配置。共用正式目录的会话按文件与任务划定负责范围，避免并行写同一部分。
- SE-001 本机闭环已签收。E0 已验证 iPhone Safari 可信 HTTPS；E2 安装成功，普通 Safari 可以进入飞牛桌面。`0.1.0-2` 确认转发 Host 丢失 5667 导致白屏。E1 修复包 `0.1.0-3` 已升级，普通 Safari 的 HTTPS 桌面重开应用后首页已渲染。竖屏桌面窗口显示不全，iPhone Safari 直开应用前缀已确认显示完整，下一步在直开页验证保存和重开公开测试记录。[设备验收台账](validation/iphone-fnos-acceptance-plan.md)
- 后续复测成功时，将修复包指纹、设备版本、实测操作与结果回填 [fnOS App 开发手册](fnos-app-development-handbook.md)。首页和保存通过即可更新网关章节，双账号、相机及停启各自在取得证据后签收。
- 2026-12-02 用户校正了制作流程的验收口径。E1 双文件入口覆盖现成 JPG 与 MP4 的配对保存；A1 要从同一张实况照片取得最终封面和动态资源，A2 要先选视频、在应用内截取片段，再从片段选帧或另选本地图片作封面。两条制作流程分别验收。[A1、A2 产品流程](PRD.md#流程-a-使用手机素材)
- F08 的「我的照片」批量打印登记已在本机网页实现，沿用现有 Go 接口和数据模型。本轮 E1 修复包保留冻结网页，F08 进入设备验收时需另行授权构建新版本。[F08 设计、实测与交接](../domain-model/tasks/F08/progress.md)

## 开始工作时读取

1. `README.md` 和 `docs/PRD.md`，了解一期范围、已确认流程与待定细节。
2. `docs/technical-selection/TECHNICAL_SELECTION_EVALUATION.md`，了解已裁定的 Go 主服务和 TypeScript 网页端，以及其余待验证项。
3. `docs/technical-selection/REVIEW_BRIEF.md` 与两份原始报告，了解独立评估依据。
4. `docs/POC_REFERENCE.md`，按需要只读查看原型证据和源码。
5. [一期架构](design/phase-1-architecture.md)及 [SE-001 研发进度](../domain-model/tasks/SE-001/progress.md)，接续设计与首个研发任务。

首个任务 SE-001 按详细设计 v0.3 实施一条预配对素材从导入到保存、登记和扫码的持久化闭环。本机启动命令见 [README](../README.md)，验证证据与后续范围见 [SE-001 研发进度](../domain-model/tasks/SE-001/progress.md)。

## 一期与二期

一期是 NAS 自托管的 AR 照片制作、映射、个人与共享相册、登记去重及手机扫描播放。流程 B 的飞牛相册接入待验证。家庭成员使用同一 NAS 的不同飞牛账号。

二期记录人工语音与文字纪念，独立展示页面及可行性留待二期分析。

## 协作产出

Claude 维护 `docs/technical-selection/claude-evaluation.md`，Gemini 维护 `docs/technical-selection/gemini-evaluation.md`，Codex 维护综合评估。新增事实注明来源、日期及是否实测。报告原文中的历史项目名和源码路径按 `docs/POC_REFERENCE.md` 解读。
