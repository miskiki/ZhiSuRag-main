# 分析报告模块 · 开发规划

**Goal:** 在对话内新增分析报告能力（选多份文件 → 智能体取数与核验 → 结构化报告 → 导出 Word/PDF），且不改变任何既有业务行为。

**Spec:** `docs/superpowers/specs/2026-11-02-analysis-report-design.md`（现状勘查部分为准；入口与模板部分以本文件更新后的结论为准）。

**Architecture:** 新增独立包 `internal/report`，依赖倒置接入 DI 容器。不改 chat pipeline、不改 agent 默认工具集、不共用进程内 DuckDB。报告自身的取数、核验、渲染逻辑全部内聚在该包内，只通过窄接口调用既有能力。

**Tech stack:** 既有 Go 服务与 Gin 路由、`database/sql` + DuckDB 独立文件库、`chat.ChatOptions.Format` 做结构化输出约束、既有 `fileService` 与 `message.Artifacts` 承载产物。

## 0. 环境前置（开始编码前必须先解决）

当前开发机 **没有 Go 工具链**（`go: command not found`，`go.mod` 要求 1.26.0），**Docker Desktop 也未运行**（`docker` 连不上 `npipe:////./pipe/dockerDesktopLinuxEngine`）。这意味着现阶段无法编译、无法跑测试。

两条路，任选其一，否则 P0 只能在无法验证的状态下盲写：

1. 启动 Docker Desktop。仓库自带 `docker/Dockerfile.app`（`golang:1.26-bookworm`），可用一次性容器做编译与测试，不需要装本地 Go。
2. 安装 Go 1.26。注意本仓库依赖 CGO（duckdb、sqlite_vec），Windows 下需要 MSYS2 或 MinGW 提供 gcc，配置成本高于方案一。

推荐方案一，与仓库既有做法一致（参见 `docs/superpowers/plans/2026-10-29-excel-chunking.md` 使用容器内构建的验证记录）。

## 1. 解耦边界（先定不可越过的线）

这三条是硬约束，任何实现细节与之冲突都以这三条为准。

**边界一：不碰 chat pipeline**

不修改 `internal/application/service/chat_pipeline/` 下任何文件，尤其不改 `PluginDataAnalysis`。普通模式（非智能体）的表格问答保持原样，报告能力只在智能体路径下提供。

理由：那条链路是所有普通对话的公共路径，改动它等于对所有用户生效。

**边界二：不碰 agent 默认工具集**

`internal/agent/tools/definitions.go` 的 `DefaultAllowedTools()` **不加入**任何报告工具。新增工具只出现在可选定义列表里，必须由智能体显式勾选。

理由：`DefaultAllowedTools()` 是 `config.AllowedTools` 为空时的兜底（`agent_service.go:574`）。往里加一个 tool，会让所有历史智能体的行为当场改变——这是最隐蔽的一类回归。

**边界三：不共用 DuckDB 连接**

`internal/container/container.go:1593` 建立的 `:memory:` 实例是全进程单例，现有 `data_analysis` 依赖它。报告模块**必须使用自己的连接**，不复用该实例。

理由：`:memory:` 单例下所有会话共享一个命名空间，表名又由 knowledge ID 推导（`k_<id>`）。报告会并发建表，与现有问答撞表的概率显著上升。

## 2. 模块结构

```
internal/report/
├── doc/                      报告文档模型（纯函数，无外部依赖）
│   ├── model.go              ReportDocument / Block / Span
│   ├── validate.go           结构校验
│   └── number.go             中文序号：一、（一）1.
├── profile/                  文件画像
│   ├── profile.go            DocProfile 结构
│   └── classify.go           扩展名 + 分块特征分类
├── source/                   取数抽象
│   ├── source.go             Collector 接口、Claim/Evidence 定义
│   ├── tabular/              表格车道
│   │   ├── engine.go         独立 DuckDB 连接管理（文件库 + LRU）
│   │   ├── materialize.go    原始文件 → 表
│   │   ├── typing.go         抽样推断列类型
│   │   └── query.go          只读执行 + 超时 + 行数上限
│   └── narrative/            文档车道
│       └── retriever.go      包一层 HybridSearch
├── verify/                   核验
│   ├── verify.go             规则编排
│   └── numbers.go            数字抽取与对账
├── render/                   渲染
│   ├── renderer.go           Renderer 接口
│   └── docx/                 Word 渲染
├── config.go                 空间级配置解析（读 tenant.ReportConfig）
├── service.go                编排：PLAN → COLLECT → VERIFY → WRITE
├── handler.go                HTTP 入口
└── arch_test.go              依赖方向断言
```

依赖方向：

```
handler → service → {doc, profile, source, verify, render}
                          ↓
                 internal/types/interfaces（只依赖接口）
```

`internal/report` **不得 import** `internal/application/service`、`internal/handler`、`internal/router`。反向依赖由 `container` 完成装配。

## 3. 对既有代码的改动清单

只列必须改的。每一条都是加法，不改语义。

| 文件 | 改动 | 为何必须 | 风险控制 |
|---|---|---|---|
| `internal/container/container.go` | 末尾新增 `registerReportModule()` | DI 唯一装配点 | 函数内部任何错误只记日志并返回 nil，不参与 `must()` |
| `internal/router/router.go` | 新增一行注册 `RegisterReportRoutes` | 路由唯一入口 | handler 为 nil 时整段跳过，与既有 capability 模式一致 |
| `internal/types/tenant.go` | 新增 `ReportConfig *ReportConfig` 字段 | 空间级设置载体 | JSONB 可空，nil 时走默认值，老数据零迁移 |
| `internal/agent/tools/definitions.go` | 新增工具定义，**不进 `DefaultAllowedTools()`** | 让用户可勾选 | 定义与默认白名单分离，后者一行不动 |
| `internal/router/deployment_capabilities.go` | 新增 `Report` 能力位 | 前端据此隐藏入口 | 纯新增字段 |
| `migrations/versioned/000089_report.up.sql` / `.down.sql` | 新建两张表 | 迁移顺序命名 | 只 `CREATE TABLE`，不改既有表 |
| `frontend/src/...` | 新目录 + 一处挂载 | 产物视图入口 | 见第 6 节 |

## 4. 存储与隔离

### 3.1 表格落库（关键决策）

采用**每份文件一个独立 DuckDB 库文件**：

```
{LOCAL_STORAGE_BASE_DIR}/report-tables/{tenant_id}/{knowledge_id}.duckdb
```

- 首次使用时从 FileService 物化建表，写入 `_meta` 表记录原始文件 sha256
- 后续直接连接，sha256 未变则跳过重建
- 连接按 LRU 管理，上限可配，用完不立即删文件
- 连接池单写多读：同一库文件的写操作加进程内互斥

为什么不复用现有 `:memory:`：见边界三。
为什么不落 PostgreSQL：动态建表会把注入面和权限问题引到业务库，且报告表是临时性数据，不应与业务表共享备份与迁移节奏。

### 3.2 新增表

```sql
-- 报告主体
CREATE TABLE report_documents (
    id              VARCHAR(36) PRIMARY KEY,
    tenant_id       BIGINT NOT NULL,
    session_id      VARCHAR(36) NOT NULL,
    message_id      VARCHAR(36),
    title           VARCHAR(500) NOT NULL,
    blocks          JSONB NOT NULL,
    status          VARCHAR(32) NOT NULL DEFAULT 'draft',
    created_by      VARCHAR(64) NOT NULL,
    data_cutoff     TIMESTAMP WITH TIME ZONE,
    created_at      TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    deleted_at      TIMESTAMP WITH TIME ZONE
);
CREATE INDEX idx_report_documents_session ON report_documents(session_id);
CREATE INDEX idx_report_documents_tenant ON report_documents(tenant_id);

-- 证据台账（与 claims 分离，便于按需加载）
CREATE TABLE report_evidences (
    id           VARCHAR(36) PRIMARY KEY,
    report_id    VARCHAR(36) NOT NULL,
    claim_key    VARCHAR(64) NOT NULL,
    kind         VARCHAR(16) NOT NULL,   -- sql | chunk
    payload      JSONB NOT NULL,
    created_at   TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX idx_report_evidences_report ON report_evidences(report_id);
```

只新建，不动既有表。

### 3.3 空间级配置

`tenants.report_config` 新增 JSONB，结构与默认值：

```go
type ReportConfig struct {
    Enabled          bool   // 默认 false，空间管理员显式开启
    ModelID          string // 报告专用模型，空则回落到空间默认
    MaxFiles         int    // 默认 5
    MaxRowsPerTable  int64  // 默认 200000，超限转"仅文档"模式
    MonthlyQuota     int    // 默认 20
    MissingEvidence  string // "drop" | "annotate"，默认 drop
    FlowbackToKB     bool   // 默认 false
}
```

## 5. 容易漏掉的横切点

这几条不属于任何单个阶段，但漏了会出事。

**4.1 权限校验（安全红线）**

报告会一次读多份文件。每一份都必须在入口处做一次"调用者是否可读该知识条目"的判断，**不能只校验知识库归属**。现有 `internal/agent/tools/scope_authorization.go` 已有同类判断逻辑，报告模块应复用同一套规则，而不是另写。

漏掉这条的后果是：用户 A 通过报告接口读到用户 B 的文件内容。

**4.2 多租户隔离**

DuckDB 库文件路径必须含 `tenant_id`，且连接管理器按租户分区，禁止跨租户复用连接。

**4.3 审计**

报告生成是一次高成本、高信息密度的操作。应写入既有 `audit_log`：谁、读了哪些文件、消耗 token、是否成功。字段不够就扩展 payload，不改表结构。

**4.4 长任务与取消**

一份报告 15–30 次 LLM 调用，耗时以分钟计。

- 全程传 `context`，前端断开即取消，避免继续烧 token
- 进度通过 SSE 推送，不能只返回一个 loading
- 服务重启时未完成的任务标记为 `failed`，允许用户重试，不做断点续跑（第一版明确不做）

**4.5 配额与限流**

接入既有 `internal/ratelimit`。月度配额用 `report_documents` 计数即可，不额外建表。

**4.6 模型能力差异**

结构化输出依赖 `chat.ChatOptions.Format` 的 JSON Schema 约束。小模型在该模式下可能返回不合法 JSON，必须有解析失败的处理路径：重试一次，再失败则降级为"文本报告 + 明确提示"，不允许直接抛错给用户。

## 6. 分阶段任务

每个阶段结束都必须能独立验证，且不引入未完成的半成品行为。

### P0 契约与骨架（不改任何既有行为）

- [ ] 建 `internal/report/doc`，实现 `ReportDocument` 与结构校验（block 数、层级、span、空段落）
- [ ] 实现中文序号 `number.go`，覆盖 1–99 与跨百
- [ ] 写 `arch_test.go`：断言 `internal/report` 的所有子包不 import 禁用的三个目录
- [ ] 用样例 JSON 跑通 `validate`，不接任何服务

验收：`go test ./internal/report/...` 全绿，仓库其他包行为无变化（全量测试基线一致）。

### P1 表格车道

- [ ] `Engine`：独立 DuckDB 文件库、按租户分目录、sha256 判断重建、LRU 连接
- [ ] `materialize`：从 FileService 取原始文件建表
- [ ] `typing`：抽样 50 行推断列类型，产出带类型的 schema 描述
- [ ] `query`：只读校验（复用现有只读策略思路）、超时、行数上限、出错返回结构化错误
- [ ] 集成测试：造一份含合并表头与百分比列的 xlsx，断言聚合值与人工核算一致

验收：能在不启动 HTTP 服务的情况下，用测试代码完成"建表 → 聚合 → 得到正确数字"。

### P2 文档车道与证据台账

- [ ] 定义 `Collector` 接口与 `Claim/Evidence`
- [ ] `narrative` 车道：包一层 `HybridSearch`，限定 `KnowledgeIDs`，保留 chunk 引用
- [ ] 合并两条车道的产出为统一台账

验收：给定 1 个 xlsx + 1 个 pdf，能产出含两类证据的台账。

### P3 核验

- [ ] `numbers.go`：从正文抽取数值，与台账对账
- [ ] `verify.go`：规则编排（无来源数字、来源类型不符、空章节、单位一致性）
- [ ] 单元测试覆盖每条规则的通过与拦截

验收：构造一条含编造数字的 claim，核验后被删除或标注。

### P4 Word 渲染

- [ ] `renderer.go` 接口
- [ ] `docx`：标题层级、正文、三线表、页码、中文字体
- [ ] 用固定样例 JSON 生成文件，人工打开检查

验收：生成的 docx 在 Word/WPS 中打开，字体不乱、表格边框正确、分页正常。

### P5 接入智能体与对话

- [ ] 新增报告工具（不进 `DefaultAllowedTools()`）
- [ ] 内置 `report_analyst` 智能体预设，绑定知识库选择模式与工具集
- [ ] `service.go` 编排四阶段
- [ ] 产物写入 `fileService` 并挂到 `message.Artifacts`
- [ ] 复用 `ChatArtifactsDrawer` 展示与下载

验收：在对话里选 2 个文件，得到一份报告，右侧抽屉可下载。

### P6 PDF、产物视图与空间设置

- [ ] PDF 渲染（复用 docreader 的 LibreOffice，或同源二次渲染）
- [ ] 前端产物列表视图（二级入口，不做一级菜单）
- [ ] 空间设置页新增报告配置区块
- [ ] capability 开关接入前端，未启用时隐藏入口

## 7. 前端改动

只动三处，其余全部新增：

| 位置 | 改动 |
|---|---|
| `frontend/src/router/index.ts` | 新增一条二级路由 `/platform/artifacts` |
| 会话列表侧栏组件 | 新增一个"产物"入口项 |
| 空间设置页 | 新增报告配置区块 |

报告卡片本身是**新组件**，挂到消息渲染分支里，不改既有消息组件的布局逻辑。渲染时判断 `message.blocks` 存在则走报告卡片，否则走原渲染，保持原路径不受影响。

## 8. 如何证明没有影响既有功能

四条可执行的验证，不靠"我觉得"：

1. **架构测试**：`arch_test.go` 断言依赖方向。任何人不小心从 report 包 import 了 service 包，测试立即失败。
2. **默认工具集不变**：加一个测试断言 `DefaultAllowedTools()` 的内容与基线一致，防止后续有人手滑把报告工具加进去。
3. **全量回归基线**：P0 之前跑一次全量测试并记录失败清单（本机已知有若干因 DNS 受限失败），后续每个阶段对比，只允许减少不允许新增。
4. **灰度开关**：`ReportConfig.Enabled` 默认 false。关闭时路由不注册、工具不暴露、前端不显示，等价于这个模块不存在。

## 9. 明确不做

- 不改 `chat_pipeline` 的任何 plugin
- 不改 `DefaultAllowedTools()`
- 不把报告能力挂到普通模式（非智能体）对话
- 不做断点续跑
- 不做模板（另行商定）
- 不新增一级左侧菜单
- 不引入新的外部服务容器（PDF 复用 docreader）
- 不动现有 artifact 收集逻辑（`artifact_collector.go` 保持原样）
