# 分析报告功能设计

## Intent

让用户在知识库中选定若干文件，用自然语言描述分析要求（可叠加定制模板），由智能体产出结构化分析报告作为对话第一版答复，并可导出 Word / PDF。

本文件先回答三个问题，再谈实现：

1. 文件进入系统后，实际变成了什么形态？
2. 文档型与表格型是否必须分策略？为什么？
3. 输入、中间处理、输出三段，各自要落在哪些既有能力上？

## 一、现状勘查

### 1.1 文件入库的真实路径

系统里不存在"文档型走 A 库、表格型走 B 库"的两套存储。只有一条主链路，外加一条表格专属的补充链路。

**主链路（所有文件都走）**

```
上传 → docreader 解析成 MarkdownContent → chunker.Split 重新切分 → 向量化 → 入库
```

关键点在 `internal/application/service/knowledge_process.go:3566`：入库用的是解析结果的**全文**（`convertResult.MarkdownContent`），再交给 `chunker.Split` 按自适应策略（heading / heuristic / recursive / legacy 四级降级）重新切块。docreader 自己返回的分块**不被采用**。

**表格型专属链路（仅 csv / xlsx / xls）**

`internal/application/service/extract.go:159` 的 `enqueueDataTableSummaryIfNeeded` 在文档处理完成后追加一个 `TypeDataTableSummary` 异步任务，由 LLM 生成两类额外分块并同样写入向量索引：

- `table_summary`（`ChunkTypeTableSummary`）：这张表是干什么的、多少行多少列、有哪些关键字段
- `table_column`（`ChunkTypeTableColumn`）：逐列语义说明，按字段标题切段

判定条件写死在 `internal/application/service/knowledge_util.go:40`，只有 `csv` / `xlsx` / `xls` 三种扩展名。

### 1.2 表格文件的文本长什么样

`docreader/parser/excel_parser.py:78` 的 `parse_into_text` **每一行输出一行文本**：

```
区域: 华东,销售额: 1250.5,同比: 0.12
区域: 华南,销售额: 980.0,同比: 0.08
```

刻意做到"每行自带列名"，好处是切块后任意一块都能自解释；代价是全文没有真正的表格结构。

**所以"分块 + 再入一个表格数据库"这个理解需要修正**。库里没有常驻的表格库，同一个原始文件会经历三次彼此独立的派生，彼此之间没有任何指针关联：

| 时序 | 做什么 | 产物 | 是否持久化 |
|---|---|---|---|
| ① 入库·文本 | 解析成 `列名: 值` 文本 → `chunker.Split` 切块 | 行级文本块 | 是（向量库 + 关系库） |
| ② 入库·语义 | 原始文件 materialize → DuckDB 建表 → `SELECT * LIMIT 10` 采样 → LLM 生成表摘要与列说明 → 切块 | `table_summary` / `table_column` 块 | 是（向量库）。**中间那张 DuckDB 表用完即 DROP** |
| ③ 查询·计算 | 原始文件再次 materialize → 再建一次表 → 跑 SQL | 查询结果 | **否**，会话结束 DROP |

关键事实：

- DuckDB 表不是"注册"进某个库的，表名由 knowledge ID 推导（`k_<id>`，`data_analysis.go:788`），生命周期只有一次调用或一个会话，没有 schema 缓存。
- ② 是表格与文档的分水岭：**表格在入库时被"读懂"过一次**（靠 DuckDB 采样喂 LLM），文档从头到尾没有这个过程。
- 同一个文件在一次完整流程里至少 materialize 两次（入库一次、每次分析一次），每次都要从对象存储拉取 → 解密 → 解压 → 建表。十万行级 xlsx 单次需数秒到十几秒。这一成本在现有对话式分析里尚可接受，但报告功能会对同一批表格连续发起多次 SQL，会明显放大。

### 1.3 可以直接复用的能力

| 能力 | 位置 | 说明 |
|---|---|---|
| 会话绑定指定文档 | `internal/types/agent.go:124` `SessionAgentConfig.KnowledgeIDs` | 后端已支持按文档而非整库限定范围 |
| 前端选文件 | `frontend/src/components/Input-field.vue:506` `selectedFileIds` | 输入框已有选中文件的气泡与传参 |
| 表格取数 | `data_schema` + `data_analysis` 工具 | schema 探查 + DuckDB SQL，仅 SELECT |
| 文档取数 | `knowledge_search` / `list_knowledge_chunks` / `grep_chunks` | 支持 `knowledge_ids` 与 tag 限定 |
| 文件类型查询 | `get_document_info`（`:273` 输出 `File Type`） | 但只能逐个查，一次一个 |
| 产物下载 | `internal/handler/session/artifact_download.go:151` | 流式下载，走 `message.artifacts[index]` |
| 产物展示 | `frontend/src/views/chat/components/ChatArtifactsDrawer.vue` | 右侧抽屉，含刷新后回拉元数据 |
| SQL 分析预设 | `config/prompt_templates/agent_system_prompt.yaml:182` `data_analyst` | 已有 Schema First / 只读 / 迭代修正的约束 |

### 1.4 缺口

| 缺口 | 影响 |
|---|---|
| 没有文件画像，Agent 不知道手里哪份是表格 | 只能靠 `get_document_info` 逐个试，浪费轮次且容易选错策略 |
| 没有报告编排（大纲 → 分节 → 核验） | 一次性输出，跑偏后无法局部重来 |
| 没有模板机制 | `template_id` 目前只用于 sandbox / config，与报告无关 |
| 没有任何 docx / pdf 渲染能力 | `go.mod` 只有 `chromedp`、`excelize`，无 docx/pdf 库 |
| 产物只能来自沙箱 | `internal/sandbox/manager.go:242` 空 `SANDBOX_TYPE` 落到 disabled，默认部署下产物链路是断的 |

## 二、为什么必须区分文件类型

不是"最好区分"，是**不区分就一定算错**。四个具体陷阱：

### 陷阱 1：向量检索对聚合问题无效

表格入库是行级文本块，一个 512 字符的块大约装 5–8 行。问"华东区全年销售额合计"时：

- 向量检索会命中若干包含"华东"的行
- 但**找不到"合计"这个值**，因为库里根本没有这个数
- 模型只能把检索到的几行加起来 —— 而它拿到的往往只是全部行的一个子集

这是最危险的一类错误：**答案看起来像对的，但数字是错的**。

### 陷阱 2：PDF / Word 里的表格无法计算

`internal/infrastructure/docparser/html_table_normalizer.go` 会把解析器输出的 `<table>` 转成 Markdown 表格文本。检索能命中"这张表里有个华东 1250.5"，但没有任何结构化表示可供聚合。

所以同样一句"合计多少"，在 Excel 里能算对、在 PDF 里只能瞎猜 —— **同一份知识库里，两种文件的答案可信度完全不同**。

### 陷阱 3：表头被拍平，多维语义丢失

`excel_parser.py:150` 的 `_stable_header_labels` 会填充合并单元格、给空列名兜底，但输出仍是单层列名。遇到"两行表头 + 合并单元格 + 单位在表头"的典型业务报表：

```
2024年        2025年
销售额 同比   销售额 同比
```

拍平后可能变成 `销售额 / 同比 / 销售额_2 / 同比_2`，**年份归属丢失**。这时任何基于 SQL 的聚合都会张冠李戴。

### 陷阱 4：数值被字符串化，精度与单位不可靠

DuckDB 建表统一用 `all_varchar=true`（`data_analysis.go:441`、`:555`），所有列先当字符串。好处是脏数据不会建表失败，代价是：

- `1,234.56` 需要显式去逗号再 CAST
- `12%` 与 `0.12` 混存时，直接 AVG 会得到无意义结果
- 单位写在列名里（`销售额（万元）`）时，模型极易当成元

## 三、方案总览

```
输入              中间处理                     输出
────────────────────────────────────────────────────────────
选文件 ──┐
写要求 ──┼─→ 文件画像 ─→ 分派策略 ─→ 证据台账 ─→ 报告 blocks ─→ 前端渲染
选模板 ──┘     │            │            │                        │
               │            ├ SQL 车道（表格）                    └→ 导出 docx/pdf
               │            └ RAG 车道（文档）
               └ 注入 system prompt
```

核心原则三条：

1. **文件画像由后端算，不让模型猜。** 受理请求时一次性分类完毕，写进 system prompt。
2. **表格走 SQL，文档走检索，两条车道并行，结果在证据台账汇合。** 不让模型自己决定用什么工具取数。
3. **报告是结构 JSON，不是 Markdown。** 前端渲染、docx 导出、pdf 导出共用同一份数据。

## 四、输入层设计

### 4.1 请求体

```
POST /api/v1/sessions/:id/report   （或复用 chat stream，加 report 参数）
{
  "knowledge_ids": ["d1", "d2", "d3"],
  "requirement": "对比三个区域的销售表现，指出下滑原因",
  "template_id": "sales_review",        // 可选
  "options": { "include_charts": false }
}
```

复用现有 `knowledge_ids` 语义，不新增概念。

### 4.2 文件画像（新增）

受理时对每个 knowledge 计算一次 `DocProfile`：

```go
type DocProfile struct {
    KnowledgeID string
    Title       string
    Kind        string // document | spreadsheet | image | faq | wiki
    FileType    string // pdf / docx / xlsx ...
    ChunkCount  int
    HasTableSummary bool   // 是否存在 table_summary 分块
    RowCount    int        // 表格类：来自 data_schema，懒加载
}
```

分类规则（扩展名优先，分块特征兜底）：

| 条件 | Kind | 依据 |
|---|---|---|
| `csv` / `xlsx` / `xls` | `spreadsheet` | `knowledge_util.go:40` 同一份白名单 |
| 存在 `table_summary` 分块但扩展名不是表格 | `spreadsheet`（降级） | 说明是导入时被识别成表格的变体 |
| `png` / `jpg` / `jpeg` / `bmp` / `webp` | `image` | 只有 OCR 文本，无结构 |
| `type == faq` | `faq` | 直接排除出报告范围 |
| 其余 | `document` | 默认 |

画像结果以紧凑文本注入 system prompt，例如：

```
本次可用资料：
- d1「2025年华东区销售明细.xlsx」表格 1.2 万行（可用 SQL 聚合）
- d2「2025年度经营分析.pdf」文档 86 块
- d3「渠道政策说明.docx」文档 34 块
```

**这一步取代了让模型反复调用 `get_document_info` 的做法**，直接消掉 2–4 轮工具往返。

### 4.3 模板（后期）

模板的载体与维护方式另议，本期不实现。但请求体保留 `template_id` 字段，让后续接入不需要改接口。

在没有模板的情况下，用一份**固定的默认骨架**兜底，保证输出结构稳定：

```
一、背景与范围
二、核心发现
三、数据支撑
四、风险与限制
五、建议
```

骨架写入报告编排的 prompt，章节内容仍由智能体根据文件和用户要求填充。这样即使没有模板，同一类需求的输出也有一致的形状，用户不会每次看到完全不同的结构。

模板接入时只需替换骨架来源，其余链路不变。

## 五、中间处理设计

### 5.1 四阶段编排

| 阶段 | 输入 | 输出 | 失败处理 |
|---|---|---|---|
| PLAN | requirement + 模板 + 画像 | 章节清单，每章声明所需证据类型 | 模板非法则拒绝并回显原因 |
| COLLECT | 章节清单 | `claim[]`，每条带 `evidence[]` | 单章失败不阻塞，标记 `partial` |
| VERIFY | claim 集合 | 通过 / 打回 / 降级 | 无证据的句子直接删除，不重写 |
| WRITE | 通过核验的 claim | 报告 blocks | — |

章节之间可并行，但同一张表的 SQL 必须串行复用同一份 DuckDB 连接（避免重复 materialize）。

### 5.2 SQL 车道（表格类）

针对陷阱 2 / 3 / 4 的具体对策：

1. **一次性建表**：受理时把所有 `spreadsheet` 类文件 materialize 并建表完毕，而不是每次工具调用重建。会话级缓存，键为 `session_id + knowledge_id`。
2. **类型推断后置**：建表仍用 `all_varchar`，但建完后立刻跑一次列画像 —— 抽样 50 行，判断每列是数值 / 百分比 / 日期 / 文本，结果写进 schema 描述交给模型。模型看到的是 `销售额 numeric(万元)` 而不是 `销售额 varchar`。
3. **强制 CAST 模板**：schema 里对疑似数值列直接给出可用的表达式，如 `TRY_CAST(REPLACE("销售额", ',', '') AS DOUBLE)`，减少模型自由发挥。
4. **表头校验**：若检测到列名含"2024年/2025年"这类年份前后缀，或存在 `_2` 后缀，PLAN 阶段先反问用户列含义，不硬猜。

### 5.3 RAG 车道（文档类）

1. 按章节生成 2–3 条检索 query（不是把用户原话丢进去）
2. `knowledge_search` 带上 `knowledge_ids` 限定 + 章节关键词
3. 命中后必须保留 `chunk_id`，这是引用的锚点
4. 章节正文的每个断言都要挂 `cites`

### 5.4 证据台账

两条车道统一产出同一种结构，这是整个设计的枢纽：

```go
type Claim struct {
    ID       string
    Section  string
    Text     string
    Evidence []Evidence
}
type Evidence struct {
    Kind    string // sql | chunk
    // sql
    QueryID string
    SQL     string
    Value   any
    // chunk
    ChunkID string
    Quote   string
    DocID   string
}
```

### 5.5 核验规则（VERIFY）

按严重度排序，硬性拦截前三条：

1. **数字必须有来源**：正文中出现的每个数值，必须在 `Evidence` 里找得到；找不到就删掉所在分句（不是改写）。
2. **要点不能漏**：用户在要求里明确点出的分析要点，每一项都要在报告里有对应章节或段落。缺项要标记为 `incomplete` 并在文末列出，不允许静默略过。
3. **来源类型必须匹配**：`document_only` 的章节引用了 SQL 证据 → 打回。
4. 章节正文为空 → 允许，但要在报告里显式标注"本期无相关内容"，不允许编造填充。
5. 数值口径一致：同一指标在报告内出现多次时，单位和量级必须一致。

## 六、输出层设计

### 6.1 报告结构

对话答复 = 一份 `ReportDocument`：

```json
{
  "title": "2025年度华东区销售分析",
  "metadata": { "period": "2025-01~2025-12", "generated_at": "..." },
  "blocks": [
    {"type": "heading", "level": 1, "text": "一、总体情况"},
    {"type": "paragraph", "spans": [{"text": "全年销售额 ", "bold": false},
                                    {"text": "1,250.5 万元", "bold": true, "metric_ref": "total_sales"},
                                    {"text": "，同比 ", "bold": false},
                                    {"text": "-3.2%", "bold": true, "metric_ref": "yoy"}]},
    {"type": "table", "headers": ["区域","销售额","同比"], "rows": [["华东","1250.5","-3.2%"]]},
    {"type": "callout", "tone": "warning", "text": "华南区数据仅覆盖 11 个月"}
  ]
}
```

`metric_ref` 是导出后仍可追溯的关键：导出文件时可选带上"指标来源附录"。

前端把 blocks 渲染成报告卡片，同时保留对话可追问（"第三章重写""补一段渠道分析"）。

### 6.2 导出

**不走沙箱。** 沙箱默认 disabled，押在它上面必然在客户现场翻车。

新增确定性服务能力：

```
render_report(document ReportDocument, format: docx|pdf) → artifact
```

- 生成后写入 `fileService`，构造 `MessageArtifact` 挂到当前 message
- 复用 `artifact_download.go:151` 的下载路由与前端抽屉，**前端零改动**
- docx 与 pdf 必须来自同一份 blocks，保证样式一致

技术选型留待实现阶段定，但方向明确：docx 用 Go 库直接渲染；pdf 复用 `docreader` 镜像里的 LibreOffice（`Dockerfile.docreader:138` 已装），给 gRPC 加一个 `Convert` 方法，不为 PDF 单独引一个容器。

### 6.3 表格与图片

第一版报告只出 heading / paragraph / table，不出图表。原因：图表进 docx 需要静态渲染（Plotly/kaleido 或 ECharts SSR），是一条独立工作量，不应阻塞主链路。`chart` block 类型先在 schema 里留位。

## 七、分阶段落地

| 阶段 | 内容 | 验收标准 |
|---|---|---|
| P0 | 文件画像 + SQL/RAG 双车道取数 + 证据台账 | 给定 2 表格 1 文档，能取到全部指标且每个数字有来源 |
| P1 | 报告 blocks + 前端渲染 + 对话追问 | 答复即报告，可追问局部重写 |
| P2 | docx 导出 | 下载的 Word 版式正确、中文字体不掉字 |
| P3 | pdf 导出 | 与 docx 同源同版式 |
| P4 | 核验强化 + 图表 | 无来源数字被拦截；表格数据可出图 |
| 后期 | 模板机制 | 载体与维护方式另议，接口已预留 |

P0 是关键，它决定这个功能是"能演示"还是"能交付"。

## 八、验收方式

- 单元：画像分类、证据核验（无来源数字必须被删）、模板解析
- 集成：构造 1 个 xlsx（含合并表头与百分比列）+ 1 个 pdf，跑完整链路，断言指标值与人工核算一致
- 导出：人工打开 docx 检查字体、表格边框、页码

## 九、开放问题

1. **报告是否入知识库**：产物是否回流成可检索的知识条目（利于下次复用，但会污染检索结果）。
2. **并发与成本**：一份多章节报告的 LLM 调用约 15–30 次，是否需要按空间限流。
3. **模板载体**：后期商定。
