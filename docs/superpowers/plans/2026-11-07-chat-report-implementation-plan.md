# 聊天报告编辑、导出与 Skill 模板 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking. Only use delegated execution if the user chooses it.

**Goal:** 在正常报告回复中提供独立编辑、显式版本保存、正文 Word/PDF 导出及独立入库，并以三个项目内 Skill 承载模板使用。

**Architecture:** 报告正文与聊天引导语分离，消息保留初始快照，独立报告存储只记录显式保存的版本。前端共享 Markdown 编辑控件但分离报告与知识库流程；三个技能使用已有权限和加载机制，导出统一读取已保存快照。

**Tech Stack:** 现有 Go/Gin/GORM 后端，Vue 3/TypeScript/Pinia/TDesign 前端，项目内 Skill 与 YAML 模板，已有 OOXML 与 gopdf 排版基础。Markdown 后端解析器优先复用项目依赖；依赖调整须在任务 3 实证后确定。

**Spec:** `docs/superpowers/specs/2026-11-07-chat-report-design.md`，状态为供评审，实施前以用户审阅结果更新。

## Global Constraints

- 报告回答操作顺序固定：**复制｜收藏入知识库｜编辑报告｜导出 Word｜导出 PDF**。
- 报告编辑抽屉无知识库选择、发布、入库按钮，也不调用知识库保存接口。
- 未保存的修改只存在当前抽屉内存，不进入报告记录，不参与导出和入库。
- 导出与入库统一使用最新已保存版本；没有编辑版时使用初始正文 V1。
- 不新增报告任务悬浮层、任务预览入口和常驻“新建报告”入口。
- 三个模板为 monitoring / employment / bottom_line；章节与指标以现有 YAML 为唯一来源。
- 不能整体回退或覆盖工作区已有的未提交改动。
- 下文接口与新文件为拟新增；已有文件以任务开始时的实际内容为准。迁移编号实施前复核，当前可用编号为 versioned/000089、sqlite/000014。

## Review Focus

1. 已保存 V2 后再编辑未保存，聊天和编辑抽屉导出均为 V2，入库也为 V2；任务 1、4、5、6 验证。
2. 完成回调重复、断流、页面刷新、模型轮次上限不能制造重复版本或把思考内容当报告；任务 1、2、7 验证。
3. 模板关键词出现在资料、否定句或概念问答中不能误触发；任务 2 验证。
4. 长中文表格、用户改过的标题序号、无附件报告不能被旧严格契约拒收或静默丢失；任务 3 验证。
5. 同租户其他用户、共享智能体、跨会话资源、并发保存与收藏期间版本变化不能导致越权或错误快照；任务 1、5、6 验证。

## 执行顺序与里程碑

任务 1 → 2 → 3 → 4 → 5 → 6 → 7。按阶段交付：后端正文与版本闭环（1–3）、聊天与编辑闭环（4–5）、独立入库和记录收口（6–7）。任务完成后提交本任务涉及文件，禁止 `git add .`；是否提交由执行时用户授权与仓库规则决定。

## Task 1：报告快照、版本库与统一内容解析

**Files**
- 新增：`internal/types/report.go`、`internal/types/interfaces/report.go`。
- 新增：`internal/application/repository/report.go`、`report_test.go`。
- 新增：`internal/application/service/report_document.go`、`report_document_test.go`。
- 修改：`internal/types/message.go`、`internal/application/service/message.go`、`internal/container/container.go`。
- 新增：`migrations/versioned/000089_chat_reports.{up,down}.sql`、`migrations/sqlite/000014_chat_reports.{up,down}.sql`，编号需复核。

**Interfaces**
- 消息可选 `report_snapshot`：`{title, body_markdown, template_id?, body_hash}`，只在完整报告回答中存在。
- `Report`：`id, tenant_id, owner_user_id, session_id, message_id, latest_revision, created_at, updated_at`；唯一键为租户与来源消息。
- `ReportVersion`：`report_id, revision, title, body_markdown, body_hash, template_id?, editor_user_id, created_at`；报告 ID 与 revision 联合唯一。
- 新服务 `ResolveSnapshot(ctx context.Context, messageID string, revision *int) (ReportContent, error)`；revision=nil 解析最新已保存版，没有记录则取消息初始快照 V1。
- 新服务 `SaveVersion(ctx context.Context, messageID string, baseRevision int, title, markdown string) (ReportContent, error)`；首存创建记录并保留 V1；修改则追加 V2，无变化则只保留 V1；后续用事务/CAS 更新。
- `ReportContent` 包含 `report_id?, message_id, revision, title, body_markdown, body_hash, template_id?`。所有方法从 ctx 取当前身份并校验来源会话访问与编辑权限。

- [ ] 记录 `git status --short` 与相关文件差异，明确旧报告改动基线。
- [ ] 编写失败测试 `TestResolveInitialSnapshot`、`TestSaveCreatesV1AndV2`、`TestUnchangedSaveIsIdempotent`、`TestSaveConflictKeepsLatest`、`TestReportAccessRequiresSessionPermission`；断言未显式保存不出现在记录列表。
- [ ] 运行 `go test ./internal/application/repository ./internal/application/service -run 'Test(ResolveInitialSnapshot|SaveCreatesV1AndV2|UnchangedSaveIsIdempotent|SaveConflictKeepsLatest|ReportAccessRequiresSessionPermission)' -count=1`，确认新增测试因缺少功能失败。
- [ ] 实现模型、迁移、消息快照持久化、版本事务和上述服务；报告内容上限按现有文档 100000 字符处理，空正文拒绝，保存标题不超过 300 字符。
- [ ] 补测跨租户及同租户无会话权限访问、并发首存、重复保存、服务重启后读取；分别验证项目支持的数据库迁移路径。
- [ ] 运行本任务测试通过，提交仅本任务文件。

## Task 2：三个报告 Skill 与完整报告回答协议

**Files**
- 新增：`skills/report-monitoring/SKILL.md`、`skills/report-employment/SKILL.md`、`skills/report-bottom-line/SKILL.md`。
- 新增：`internal/agent/tools/report_template.go`、`report_template_test.go`、`finalize_report.go`、`finalize_report_test.go`。
- 新增：`internal/agent/report_result_test.go`、`internal/agent/skills/report_skills_test.go`。
- 修改：`internal/agent/{engine,act,finalize,prompts}.go`、`internal/agent/tools/{definitions,capabilities}.go`。
- 修改：`internal/application/service/{agent_service,session_agent_qa}.go`、`internal/handler/session/agent_stream_handler.go`、`internal/event/event_data.go`、`internal/types/agent.go`。
- 修改：实际 Skill 部署与加载入口（以 `tenant_skill_source.go`、`internal/agent/skills/tenant_source.go`、`config/config.yaml` 及镜像/挂载配置为核对范围，按现有机制接入）。

**Interfaces**
- `read_report_template` 输入 `{template_id}`，仅返回允许的三大模板结构及规范；其实现读取现有 YAML，不允许任意路径。
- `finalize_report` 输入 `{title, body_markdown, template_id?, intro?, outro?}`；结果写入本轮结构化状态，返回短确认，正文不走普通工具输出截断。
- 新事件字段 `report_snapshot?` 仅在报告完成时发送，历史消息返回相同结构；沿用 final_answer 和当前 assistant message ID。
- 最终报告正文必须与聊天中显示的正文一致；达到工具轮次上限仍按同一完成协议输出，失败或取消不标记完整报告。

- [ ] 编写测试 `TestExplicitReportSkillWins`、`TestReportIntentRoutesTemplate`、`TestConceptQuestionDoesNotRoute`、`TestNegatedAndQuotedKeywordsDoNotRoute`、`TestGenericReportHasSnapshot`、`TestReportFinalAnswerEqualsBody`、`TestLongReportNotTruncated`、`TestCanceledReportHasNoSnapshot`。
- [ ] 运行 `go test ./internal/agent/... ./internal/handler/session -run 'Report|ReportSkill|ReportIntent|ConceptQuestion|NegatedAndQuoted' -count=1`，确认失败原因是待实现功能。
- [ ] 编写三份 Skill：触发示例/反例、调用模板资源、使用现有检索与取数能力、来源及数据缺失规则、完成工具协议；禁止把“读过技能”当成报告已完成。
- [ ] 在现有技能白名单和本轮选择范围内做显式选择优先、自动意图匹配；冲突且无法判定时对话澄清；普通报告使用通用正文协议。仅加载 Skill 不要求沙箱可用。
- [ ] 接通本轮状态、所有回答完成分支、消息持久化与 SSE；禁止使用 thinking fallback 作为报告正文。
- [ ] 验证技能包可从部署后的实际技能来源读取，未启用/未授权时不生效；长文与重复事件测试通过后提交本任务文件。

## Task 3：独立正文导出服务与 HTTP 契约

**Files**
- 新增：`internal/report/export/{document,markdown,docx,pdf,service}.go` 及相应 `_test.go`。
- 新增：`internal/handler/report_document.go`、`report_document_test.go`。
- 修改：`internal/router/routes_report.go`、`internal/container/container.go`。
- 按需复用/提取：`internal/report/render/docx/`、`internal/report/render/pdf/` 公共排版部分；不得放宽 `internal/report/doc/doc.go` 的原校验。
- 新增：`frontend/src/api/reportDocument.ts`、`frontend/src/types/report.ts`。

**Interfaces**
- `GET /api/v1/report-documents/by-message/:message_id`：返回 ResolveSnapshot 与保存状态。
- `POST /api/v1/report-documents/by-message/:message_id/versions`：`{base_revision,title,body_markdown}`，返回版本快照；版本冲突 409，空正文/超限 400。
- `GET /api/v1/report-documents/by-message/:message_id/export?format=docx|pdf&revision=N`：revision 缺省取调用时最新已保存版，无记录取初始 V1；仅接受服务端存储内容，不接受草稿正文。
- `GET /api/v1/report-documents`：分页列出用户有权查看且显式保存的报告。
- `GET /api/v1/report-documents/:id/versions`：历史版本元数据列表，不在列表一次加载全文。
- 无权或不存在 404，能力不可用使用现有能力错误约定；下载带正确 MIME 与中文 Content-Disposition。
- `ExportSnapshot(ctx context.Context, content ReportContent, format string) ([]byte,error)`；内部 Markdown AST 独立于旧分析证据契约，两个格式使用同一 AST。

- [ ] 编写正文解析与下载测试：导语不进入文件、正文内相似词保留、中文表格、跨页长行、列表、粗斜体、引用、链接、标题序号、无附件、格式非法、无权限、V2 缓存隔离、未保存草稿不进入请求。
- [ ] 先用真实三模板样例与编辑器格式样例验证旧渲染基础的覆盖，选择现有或最小 Markdown AST 解析依赖；固定图片/公式/图示支持矩阵，不能支持的格式明确拒绝并显示原因。
- [ ] 实现导出 AST、Word/PDF 适配和受权限保护的资源加载；原分析来源校验不改变。保留标题顺序和用户编号，不自动重复编号。
- [ ] 实现上述 HTTP 路由、身份校验和前端 API；读接口沿用会话查看权限，保存/入库需编辑/贡献权限；不能仅依赖租户身份。
- [ ] 运行 `go test ./internal/report/... ./internal/handler ./internal/router -run 'Report|Export|Markdown' -count=1`，验证新增测试通过及旧分析回归通过。
- [ ] 打开生成的 DOCX、PDF 逐页核对真实中文样例，特别是表格跨页与字体。相关文件和依赖变更单独提交。

## Task 4：聊天报告按钮及统一快照状态

**Files**
- 新增：`frontend/src/composables/useReportDocument.ts`、`useReportDocument.test.ts`。
- 新增：`frontend/src/components/chat/ReportAnswerActions.vue`。
- 修改：`frontend/src/views/chat/components/{botmsg,AgentStreamDisplay}.vue`。
- 修改：`frontend/src/composables/useChatStreamHandler.ts`、`frontend/src/utils/chatMessageShared.ts`，以及实际承载消息类型的声明。
- 修改：`frontend/src/i18n/locales/{zh-CN,en-US,ko-KR,ru-RU}.ts`。

**Interfaces**
- `useReportDocument(messageId: MaybeRef<string>)` 提供 `snapshot, loading, error, refresh(), save(input), exportSaved(format)`，按 message ID 共享最新已保存状态，禁止混入编辑草稿。
- `ReportAnswerActions` 接收 messageId 和完整报告状态，发出 edit/collect 事件；复制与收藏可保留父组件实现，DOM 操作顺序严格一致。
- 普通回答不展示编辑与两个报告导出按钮；工具栏在完整报告回答完成后启用。

- [ ] 编写测试 `reportActionOrder`、`ordinaryAnswerKeepsOriginalActions`、`completedReportOnly`、`historyReloadRestoresReport`、`sameMessageUsesLatestSavedSnapshot`，验证 Agent 与非 Agent 回答路径。
- [ ] 完成 SSE、历史消息和会话切换的数据映射；不能仅存于前端内存导致刷新丢失报告类型。
- [ ] 实现按钮与下载加载态/错误态，小屏允许按同一顺序换行，保留键盘可用性和清晰名称。
- [ ] 测试请求参数只含消息 ID、格式和版本，不提交草稿；保存后所有已挂载工具栏读取新版本。
- [ ] 在 frontend 运行 `npm run test -- src/composables/useReportDocument.test.ts`、`npm run type-check`，成功后提交本任务文件。

## Task 5：独立右侧报告编辑抽屉

**Files**
- 新增：`frontend/src/components/markdown/MarkdownEditor.vue`、`frontend/src/components/report/ReportEditorDrawer.vue`。
- 新增：`frontend/src/utils/reportEditorState.ts`、`reportEditorState.test.ts`。
- 修改：`frontend/src/components/manual-knowledge-editor.vue`、`frontend/src/stores/ui.ts`、`frontend/src/App.vue`（全局挂载报告编辑抽屉）。

**Interfaces**
- 共用 `MarkdownEditor` 只接收 `modelValue`、发出 `update:modelValue`，提供现有格式工具与编辑/预览；不得自行请求知识库或报告 API。
- UI store 新增 `openReportEditor({messageId})`、`closeReportEditor()` 及独立可见状态，不复用 manualEditorKnowledgeId。
- 报告抽屉维持 `savedSnapshot`、`draftTitle`、`draftMarkdown`、`baseRevision`、`dirty`；导出只调用 `exportSaved(format)`。
- 章节调整支持添加/删除、改标题层级、调整章节顺序；移动章节包含其子章节及正文，保留代码块和表格。章节由 Markdown AST 识别，不能用单行正则误识别代码块中的 #。

- [ ] 编写状态测试：V1 编辑未存导出 V1；保存 V2 后再改导出 V2；保存失败保留草稿；无变化保存不追加；切换消息不串稿；409 不覆盖远端版本。
- [ ] 提取最小 Markdown 编辑控件，先回归知识库原有草稿保存与发布；不重构知识库表单和状态。
- [ ] 实现报告抽屉：标题栏显示报告名/状态，正文区显示章节导航与编辑/预览，底部放“关闭｜导出 Word｜导出 PDF｜保存”，保存为主按钮，不出现入库控件。
- [ ] 完成章节操作测试，包括嵌套标题、代码块伪标题、整个章节移动、删除最后一节导致空正文的保存拒绝。
- [ ] 未保存关闭提示只处理丢弃编辑，不自动保存；未保存导出显示固定说明。只读访问者可按权限预览/导出，不展示可保存编辑。
- [ ] 在 frontend 运行 `npm run test -- src/utils/reportEditorState.test.ts src/composables/useReportDocument.test.ts`、`npm run type-check`；手工验证两种抽屉相互独立后提交。

## Task 6：收藏入知识库使用固定报告版本

**Files**
- 修改：`frontend/src/views/chat/components/{botmsg,AgentStreamDisplay}.vue`、`frontend/src/components/manual-knowledge-editor.vue`、`frontend/src/stores/ui.ts`。
- 修改：`frontend/src/api/knowledge-base/index.ts`、`internal/handler/knowledge.go`、`internal/application/service/knowledge_create.go` 中的手工知识创建接口。
- 新增：`internal/application/service/report_knowledge_test.go`，来源元数据定义放 `internal/types/report.go`。

**Interfaces**
- 收藏入口先 ResolveSnapshot，向知识库流程传 `{title,body_markdown,source_report:{message_id,report_id?,revision,body_hash}}`。
- 入库确认前后使用同一来源快照；服务端校验该快照与访问权限，再走现有入库管道。知识库表单改动只存为知识库内容，不回写报告。
- 同一来源、版本、目标知识库和相同最终内容按现有去重机制提示重复；表单修改过的内容允许另存。来源版本与入库正文均保留可追溯关系。

- [ ] 编写测试：V1 收藏、V2 收藏、V2 有未保存草稿仍收藏 V2、收藏期间新存 V3 仍入库已展示的 V2、重复收藏、无权限拒绝、知识库修改不改变报告。
- [ ] 报告收藏使用正文标题与正文，不调用会拼接用户问题的 `buildManualMarkdown`；普通回答保留原有收藏行为。
- [ ] 接通来源版本元数据与校验；本次入库内容快照固定，不在确认时悄悄替换为新版本。
- [ ] 运行 `go test ./internal/application/service -run 'ReportKnowledge' -count=1` 和前端类型检查；手工确认报告抽屉仍无入库功能，然后提交。

## Task 7：报告记录页、旧入口收口及完整验收

**Files**
- 修改：`frontend/src/views/report/ReportPage.vue`、`frontend/src/api/report.ts`（仅对旧调用做兼容/收口）、`frontend/src/stores/menu.ts`、相关语言包。
- 核对：`frontend/src/components/menu.vue`、`frontend/src/router/index.ts`、`frontend/src/config/deploymentCapabilities.ts`。
- 修改/新增：`internal/router/routes_report_test.go`、`internal/router/report_e2e_test.go`、相关前端状态测试与操作说明。
- 修改旧方案文档时只增加“被本方案取代的交互”说明，不覆盖用户已有文档改动。

**Interfaces**
- `/platform/reports` 展示显式保存的报告记录，通过新 report-documents 接口分页；不含“新建报告”按钮，包括空状态。
- 记录页编辑打开同一个 ReportEditorDrawer，历史版本只读与定版导出，不自动回滚或覆盖最新版本。
- 旧 reports 任务下载短期只读兼容，新增版本记录不受旧任务 24 小时清理影响；不把旧 job ID 解释为新报告 ID。

- [ ] 编写并执行跨接口场景：智能体完成 → 聊天导出 V1 → 编辑未保存 → 导出/收藏 V1 → 保存 V2 → 刷新 → 导出/收藏 V2 → 再编辑未保存 → 仍导出 V2 → 历史导出 V1。
- [ ] 删除/隐藏旧新建入口和面向用户的任务预览/悬浮入口，移除其前端轮询；确认原有普通技能产物功能不被误删。
- [ ] 完成记录列表、历史版本查看与下载；重复 SSE/刷新不增加版本。验证报告保存后重启、跨天仍可读取。
- [ ] 回归普通问答、三种技能主动调用、三类意图自动调用、纯主题问答、权限禁用、知识库原有编辑发布、文件下载。
- [ ] 运行 `go test ./internal/report/... ./internal/agent/... ./internal/application/repository ./internal/application/service ./internal/handler/... ./internal/router ./internal/container`。
- [ ] 在 frontend 运行本次新增状态测试、现有回答工具栏测试、`npm run check-i18n`、`npm run type-check`、`npm run build`。已有失败需与任务 1 基线区分，不能声称全部通过。
- [ ] 人工验收真实三模板 DOCX/PDF、多页中文表格、窗口缩窄、抽屉拖宽、版本冲突和网络失败。记录通过结果及未解决限制，再提交本任务文件。

## 最终验收清单

- [ ] 聊天报告下方五个按钮顺序与需求完全一致，普通回答不被误判。
- [ ] 报告编辑、报告保存、知识库入库三种职责分开，保存成功才进入报告记录。
- [ ] 未保存草稿不在数据库、报告列表、导出文件和知识库内容中出现。
- [ ] Word 与 PDF 正文、章节、表格和版本一致，开场/收尾聊天用语不会进入文件。
- [ ] 三份 Skill 真正可加载、可显式调用、可按生成意图触发；不扩大智能体已有权限。
- [ ] 无常驻新建报告按钮、无报告任务悬浮预览；旧产物兼容策略明确。
- [ ] 新版本保存、刷新后导出、固定快照入库、多窗口冲突均通过验证。

### 2026-11-07 验收记录

- 报告接口已验证初始 V1 的 Word 下载、保存 V2 后的 Word/PDF 下载，以及历史 V1 的 Word/PDF 下载。中文长表格的 PDF 生成测试通过。
- 前端报告状态、回答工具栏、多语言、类型检查及构建均通过。
- Windows 下将 MinGW 编译器目录置于测试进程 PATH 首位后，Go 测试可加载运行库。全量回归仍有技能路径分隔符、SQLite 临时文件清理、沙箱检查和租户解析器配置等失败。
- 隔离环境使用本地 Qwen 生成中文运营报告。浏览器确认答复下方的复制、收藏入知识库、编辑报告、导出 Word、导出 PDF 顺序，实际下载 Word 和 PDF，并在编辑抽屉保存了 V2。
- 真实报告中的无序列表触发了默认中文字体缺少项目符号的错误。导出器改用连字符作为无序列表标记，已增加回归覆盖。修复后的服务成功下载包含原始无序列表的 V1、V2 和历史 V1，两种格式均逐页检查了中文正文、标题和表格。
- 入库时验证了 V1 草稿保留来源版本，V2 通过配置了嵌入及摘要模型的测试知识库完成发布和解析。旧窗口尝试覆盖 V2 返回 HTTP 409。
- 本地模型分别通过周监测、就业、兜底保障意图生成报告。确认三种模板标识分别进入报告快照，六个 Word/PDF 文件均成功下载。
- 中文样例的 PDF 标题、正文、表格和列表均可读。当前换行仍可能拆开行尾数字或让逗号落到下一行。

### 专用智能体与参考版式

- 「智能报告分析」预设使用现有智能推理流程，启用文档检索、表格取数和三项报告 Skill。默认仅检索用户选定的知识材料。
- 按保存的模板标识选择导出版式。周监测用来源模板一（monitoring），兜底保障用来源模板二（thematic），就业用来源模板三（periodic）。Word 和 PDF 共用标题、正文、分级标题、A4 页边距、三线表和页码规则。报告数据未提供发文单位和期号时，版面不填这些字段。
- PDF 可用 `REPORT_FONT_TITLE` 指定小标宋 TTF，`REPORT_FONT_PERIODIC_TITLE` 可单独指定就业标题用的 GBK 字体，`REPORT_FONT_SUBHEADING` 用于楷体。验收机器缺少方正小标宋，以宋体验证 PDF；Word 保存参考模板字体名称，实际显示由本机字体决定。
- 在隔离环境用专用智能体和模拟数据生成周监测、就业、兜底保障报告，依次核对 9、7、7 个一级章节。两种格式共六份，核对了关键数值、来源及缺失标记。周监测缺少预警交叉明细时，去重合计标为未提供。

## 计划自检与实施前确认

已按本轮需求检查功能覆盖、接口命名、版本语义、任务依赖及五类易错场景。所有任务均围绕同一消息正文与版本服务，不另建平行任务系统。

需审阅的默认设计：报告记录只列显式保存内容；首次保存保留初始 V1；聊天原回答不替换；知识库入库固定点击时快照；使用内部完成工具传递正文。这些可在实施前修改，当前未执行产品改动。
