# 报告契约 v1：文档结构与证据台账

| 项 | 内容 |
|---|---|
| 对应任务 | S1-3（报告文档 Schema）、S1-4（证据台账） |
| 状态 | **待评审冻结** |
| 冻结后规则 | 字段语义不得变更；新增字段须走变更记录；删除字段视为破坏性变更 |
| 上游 | `2026-11-02-analysis-report-charter.md` 第三节（验收口径） |
| 下游 | S2 取数与核验、S3 渲染、S4 前端渲染 |

---

## 一、设计原则

这三条决定了下面所有字段为什么存在。任何字段如果无法追溯到这三条，就不该出现在契约里。

**原则一：报告是可复算的，不是可读的。**

一份报告的价值不在文笔，在于每个数字事后能被独立验证。所以每个数值都必须能定位到一条证据，而证据里必须留有可重放的查询或可回查的原文片段。

**原则二：结构先于样式。**

文档结构（blocks）与版式（docx 模板）分离。同一份 blocks 可以渲染成不同客户的 Word 版式，也可以渲染成前端卡片、PDF。模型只负责产出结构，不碰样式。

**原则三：缺失也是一种结论。**

材料里没有的指标，必须在报告里显式写出来，而不是留空或编造。所以结构里需要一种专门的块来表达"本节因材料未提供而跳过"。

---

## 二、ReportDocument v1

### 2.1 顶层结构

| 字段 | 类型 | 必填 | 约束 | 说明 |
|---|---|---|---|---|
| `schema_version` | string | 是 | 固定 `"1"` | 契约版本，用于将来兼容 |
| `title` | string | 是 | 1–300 字符，非空白 | 报告标题 |
| `metadata` | object | 是 | 见 2.2 | 发布信息 |
| `blocks` | array | 是 | 1–1000 项 | 正文块，有序 |
| `indicators` | array | 否 | 见 2.5 | 本次报告涉及的指标及其取值状态 |
| `generated_at` | string | 是 | RFC3339 | 生成时间 |
| `data_cutoff` | string | 否 | RFC3339 | 数据截止时间，用于往期对比 |

### 2.2 metadata

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `period` | string | 否 | 统计期，如 `2026年第31期` |
| `region` | string | 否 | 行政区划或组织范围 |
| `publisher` | string | 否 | 编制单位 |
| `template_id` | string | 否 | 使用的模板，自由编排时为空 |
| `source_files` | array\<string\> | 是 | 参与分析的文件标题，至少 1 项 |

### 2.3 block 类型

只有四种。**限制类型数量是刻意的**——每多一种，渲染器和核验器都要多一条分支。

#### type = `heading`

| 字段 | 类型 | 必填 | 约束 |
|---|---|---|---|
| `type` | string | 是 | `"heading"` |
| `level` | int | 是 | 1 / 2 / 3 |
| `text` | string | 是 | 1–300 字符 |

`level` 与中文序号的对应关系固定，渲染时自动生成，正文里不要手写序号：

| level | 前缀格式 | 示例 |
|---|---|---|
| 1 | 中文数字 + 、 | 一、总体情况 |
| 2 | （中文数字） | （一）分区域情况 |
| 3 | 阿拉伯数字 + . | 1. 华东区 |

#### type = `paragraph`

| 字段 | 类型 | 必填 | 约束 |
|---|---|---|---|
| `type` | string | 是 | `"paragraph"` |
| `lead` | string | 否 | ≤ 300 字符，段内小标题，渲染为加粗前导 |
| `spans` | array | 是 | 1–200 项，见 2.4 |
| `claim_key` | string | 否 | 指向 Claim，用于整段溯源 |

#### type = `table`

| 字段 | 类型 | 必填 | 约束 |
|---|---|---|---|
| `type` | string | 是 | `"table"` |
| `headers` | array\<string\> | 是 | 1–50 列 |
| `rows` | array\<array\<string\>\> | 是 | 0–500 行，每行列数与 headers 一致 |
| `caption` | string | 否 | ≤ 300 字符，表题 |
| `claim_key` | string | 否 | 指向 Claim，整表溯源 |

#### type = `callout`

用于表达"材料未提供""口径冲突""数据受限"三类情况。**这是防止静默略过的关键块。**

| 字段 | 类型 | 必填 | 约束 |
|---|---|---|---|
| `type` | string | 是 | `"callout"` |
| `tone` | string | 是 | `info` / `warning` / `missing` |
| `text` | string | 是 | 1–500 字符 |

`tone = missing` 的 callout 在渲染时必须有明显视觉区分，不可与正文同样式呈现。

### 2.4 span

段落由 span 组成，span 是**最小可溯源单元**。

| 字段 | 类型 | 必填 | 约束 | 说明 |
|---|---|---|---|---|
| `text` | string | 是 | 非空 | 文本片段 |
| `bold` | bool | 否 | 默认 false | 是否加粗 |
| `metric_ref` | string | 否 | ≤ 80 字符 | 指向 indicators 中的 key |
| `evidence_ref` | string | 否 | ≤ 80 字符 | 指向 Claim 的 key；与 metric_ref 二选一或同时 |

**为什么溯源挂在 span 而不是整段**：一段话里可能前半句有数据、后半句是判断。整段挂证据会导致核验粒度过粗，删句时误伤。span 级是能兼顾精度与实现成本的最小粒度。

### 2.5 indicators

记录本次报告涉及的全部指标及其状态。**这张表是"交代率 100%"的载体。**

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `key` | string | 是 | 指标标识，与 metric_ref 对应 |
| `label` | string | 是 | 中文名 |
| `status` | string | 是 | `valued` / `missing` / `partial` |
| `unit` | string | 否 | 单位，如 `万元`、`%`、`人` |
| `value` | number | 否 | status=valued 时必填 |
| `note` | string | 否 | status≠valued 时说明原因 |

约束：`status = valued` 时 `value` 必填；`status ≠ valued` 时 `note` 必填。

### 2.6 完整示例

```json
{
  "schema_version": "1",
  "title": "2026年第31期防止返贫监测分析报告",
  "metadata": {
    "period": "2026年第31期",
    "region": "海南省",
    "publisher": "省乡村振兴局",
    "template_id": "monitoring",
    "source_files": ["（第31期）数据材料一0826.xlsx", "政策说明.docx"]
  },
  "blocks": [
    { "type": "heading", "level": 1, "text": "总体情况" },
    { "type": "paragraph",
      "spans": [
        { "text": "截至本期，全省脱贫人口 " },
        { "text": "12.35 万户 28.71 万人", "bold": true, "metric_ref": "population_scale" },
        { "text": "，防止返贫致贫对象累计识别 " },
        { "text": "1.02 万户 2.18 万人", "bold": true, "metric_ref": "monitor_scale" },
        { "text": "。" }
      ],
      "claim_key": "c_overview_01" },
    { "type": "table",
      "caption": "分市县脱贫人口规模",
      "headers": ["市县", "户数", "人数"],
      "rows": [["海口市", "12345", "31024"], ["三亚市", "8765", "21098"]],
      "claim_key": "c_table_01" },
    { "type": "callout", "tone": "missing",
      "text": "本次材料未提供「三线预警」相关字段，按规范跳过该节细分统计，不以其他口径替代或估算。" }
  ],
  "indicators": [
    { "key": "population_scale", "label": "脱贫人口户数与人数", "status": "valued", "unit": "万户/万人", "value": 12.35 },
    { "key": "triple_warning", "label": "三线预警情况", "status": "missing", "note": "材料未提供预警等级字段" }
  ],
  "generated_at": "2026-11-02T17:30:00+08:00",
  "data_cutoff": "2026-08-26T00:00:00+08:00"
}
```

### 2.7 校验规则（硬约束，违反即拒收）

| 编号 | 规则 | 违反后果 |
|---|---|---|
| V1 | `blocks` 非空，且至少含一个 `paragraph` 或 `table` | 拒收，不进渲染 |
| V2 | `heading.level ∈ {1,2,3}`，且首个 heading 必须是 level 1 | 拒收 |
| V3 | `span.text` 不得为空白 | 拒收 |
| V4 | `table.rows` 每行列数等于 headers 长度 | 拒收 |
| V5 | 正文总字符数 ≤ 100,000 | 拒收，提示拆分 |
| V6 | `metric_ref` 必须能在 `indicators` 中找到同 key 项 | 拒收 |
| V7 | `indicators` 中 `status=valued` 必须有 `value` | 拒收 |
| V8 | 标题不得包含手写中文序号（如以"一、"开头） | 拒收，序号由渲染器生成 |

V8 看着苛刻，但它是必要的：模型很爱自己写序号，一旦结构里也带序号，渲染时会变成"一、一、总体情况"。

---

## 三、Claim / Evidence v1

### 3.1 关系

```
ReportDocument.block.span.metric_ref ──┐
ReportDocument.block.claim_key ────────┼──> Claim.key
                                       │         │
                                       │         └──> Evidence[]
                                       │                  ├── kind=sql    → 可重放的 SQL
                                       │                  └── kind=chunk  → 可回查的原文
                                       └──> indicators.key
```

三者的职责：

- **Claim** —— 一个"可以被独立核验的断言"。粒度是句子级。
- **Evidence** —— 支撑该断言的最小数据单元。一个 Claim 可有多条证据。
- **metric_ref** —— 把正文里的高亮数字锚定到指标表。

### 3.2 Claim

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `key` | string | 是 | 唯一标识，`c_` 前缀 + 语义名 |
| `section` | string | 是 | 所属章节 id |
| `text` | string | 是 | 断言原文，与报告正文一致 |
| `evidence` | array | 是 | 1–20 条 Evidence |
| `source_kind` | string | 是 | `sql` / `chunk` / `mixed` |

`source_kind` 用于执行"文档型章节不得引用 SQL 证据"这条规则（见 4.3）。

### 3.3 Evidence

公共字段：

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `kind` | string | 是 | `sql` / `chunk` |
| `value` | number | 否 | 该证据提供的数值，无则为空 |

**kind = sql**

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `query_id` | string | 是 | 本次报告内唯一的查询编号 |
| `sql` | string | 是 | 实际执行的 SQL 原文，可重放 |
| `source` | string | 是 | 来源文件（knowledge title） |
| `row_index` | int | 否 | 命中行号，聚合查询为空 |
| `column` | string | 否 | 命中列名 |

**kind = chunk**

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `doc_id` | string | 是 | knowledge id |
| `doc_title` | string | 是 | 文件标题 |
| `chunk_id` | string | 是 | 分块 id，可回查 |
| `quote` | string | 是 | 原文片段，≤ 500 字符，用于人工核对 |

**为什么 SQL 要存全文而不是存结果**：结果会过期（数据更新后重算会变），SQL 不会。存 SQL 意味着任何时候都能重放并得到当时的口径，这是"可复算"的实现方式。

### 3.4 示例

```json
{
  "key": "c_overview_01",
  "section": "sec_overview",
  "text": "截至本期，全省脱贫人口 12.35 万户 28.71 万人",
  "source_kind": "sql",
  "evidence": [
    { "kind": "sql", "query_id": "q1", "value": 123456,
      "sql": "SELECT SUM(户数) AS h, SUM(人数) AS p FROM k_9f2a WHERE 统计期='2026-31'",
      "source": "（第31期）数据材料一0826.xlsx", "column": "h" },
    { "kind": "chunk", "doc_id": "d2", "doc_title": "政策说明.docx",
      "chunk_id": "chunk-1847", "quote": "统计口径以国家防止返贫监测系统为准……" }
  ]
}
```

### 3.5 数值匹配规范

核验的核心是"正文里的数字能不能对上台账"。这一步必须精确到算法，否则实现者各写一套，结果不可比。

**抽取**：从 span.text 中识别数字 token，支持

- 千分位：`1,250.5`
- 全角数字与全角逗号
- 负号 `-` 与括号负数 `(123)`
- 后缀：`%`、`万元`、`亿元`、`万户`、`万人`、`人`、`户`

**归一化**，按顺序执行：

1. 全角转半角
2. 去千分位与空格
3. 括号负数转负号
4. 单位换算到基准（万元→元 ×10000，亿元→元 ×100000000，% → 除以 100）
5. 保留原始精度，不做四舍五入

**比对**：`|正文值 - 证据值| / max(|证据值|, 1) ≤ 0.005`（相对误差 0.5%）

容差存在的原因：报告正文常做四舍五入显示（1250.5 而库里是 1250.48）。0.5% 足以覆盖正常舍入，又不足以放过真正的错误。

**例外**：纯序数（"第一""第3项"）、年份（2026）、章节编号不参与核验。

---

## 四、核验不变量

这四条是 S2-8 的实现依据，也是验收时的测试用例来源。

### 4.1 数字必须有出处

正文中每个参与核验的数字 token，必须在某条 Claim 的 Evidence 中找到匹配值。

不满足 → 删除所在 span；若删除后段落为空，改为 `callout tone=missing`。

### 4.2 表格必须有出处

`table` block 的每个非表头单元格数值，必须来自该 block 的 `claim_key` 对应的 SQL 证据结果集。

不满足 → 整表降级，不渲染，并记 warning。

### 4.3 来源类型必须匹配

章节声明为文档型（模板中 `evidence: document_only`）时，其 Claim 的 `source_kind` 不得为 `sql`。

不满足 → 打回重写，不进入渲染。

### 4.4 缺失必须显式

`indicators` 中 `status ≠ valued` 的每一项，正文必须至少有一处 `callout tone=missing` 提及，或在该指标所属章节的 callout 中列出。

不满足 → 自动补一条 callout，位置在该章节末尾。

> 这条规则的意义：不允许"悄悄少写一节"。读者必须知道哪些内容是因为没数据才没写。

---

## 五、与渲染的映射

契约里不含任何样式信息。样式由 `style_role` 之外的一切交给渲染器决定。

| block / 属性 | docx 映射 | 前端映射 |
|---|---|---|
| `heading level=1` | 一级标题样式（黑体 16pt，段前后距固定） | h2 |
| `heading level=2` | 二级标题（黑体 14pt） | h3 |
| `heading level=3` | 三级标题（仿宋加粗 12pt） | h4 |
| `paragraph` | 正文（仿宋_GB2312 12pt，首行缩进 2 字符，行距固定值） | p |
| `paragraph.lead` | 段首加粗引导语 | strong |
| `span.bold` | 加粗 | strong |
| `span.metric_ref` | 加粗 + 可选脚注编号 | 高亮 + hover 显示来源 |
| `table` | 三线表（顶底 1.5pt、表头下 0.75pt、无竖线、表头跨页重复） | 斑马纹表格 |
| `callout tone=missing` | 带边框的说明段，不同字号 | 警示卡片 |

**字号、字体、行距的最终值由 S3-2《docx 版式规范》确定**，本契约只声明映射关系，不声明具体数值——避免版式调整时连带修改契约。

---

## 六、待评审确认项

以下三点需要决策，确认后本契约即冻结。

| 编号 | 待确认 | 备选 | 建议 |
|---|---|---|---|
| Q1 | span 级溯源是否够用 | A. span 级（本方案）／B. 整段级 | **A**。整段级删句误伤太大 |
| Q2 | 表格单元格是否需要独立溯源 | A. 整表一个 claim（本方案）／B. 每格一条 | **A**。每格溯源会让证据量爆炸，且核验成本远超收益 |
| Q3 | `schema_version` 是否现在就引入 | A. 引入（本方案）／B. 不加，以后再说 | **A**。报告数据会长期存库，早加成本几乎为零 |

---

## 七、冻结后的影响

| 若后续要改 | 影响面 |
|---|---|
| 新增 block 类型 | 渲染器 × 3（docx / pdf / 前端）+ 核验器 + 校验器 |
| 修改 span 溯源粒度 | 取数、核验、渲染、前端高亮四处同时改 |
| 修改数值匹配容差 | 只需改核验器，但已生成报告的历史核验结论会失效 |

前两项是破坏性变更，需重新评估工期；第三项是参数变更，可独立发版。

---

## 八、变更记录

| 编号 | 日期 | 变更 | 类型 | 原因 | 影响面 |
|---|---|---|---|---|---|
| C1 | 2026-11-02 | `Evidence` 新增 `result_columns`、`result_rows` | 新增字段（向后兼容） | 见下 | 核验器（S2-8）按单元格在结果集中查找；渲染与前端无需改动 |

### C1 说明：为什么表格证据要携带整个结果集

契约 4.2 要求"表格每个非表头单元格数值必须来自该 claim 的 SQL 证据结果集"，但原 `Evidence` 只有 `row_index` / `column` / `value` 三个单值字段，无法表达一张 10×3 的表。

两条路：

1. **每格一条证据** —— 30 条证据，直接撞上 3.2 节"单条断言最多 20 条证据"的上限。
2. **一条证据携带结果集** —— 新增两个字段，核验时按单元格在结果集内查找。

选 2。理由：逐格建档与整表建档的核验计算量相同（都要扫一遍结果），但前者会让证据条目数按行列数乘积膨胀，存储与传输成本都不可接受。

约束：`result_rows` 出现时 `result_columns` 必填，且每行列数必须与列名数一致，否则视为证据损坏，`Validate()` 拒绝。这条已实现并有测试覆盖。

### C2 说明：为什么单条 SQL 只产出一条证据

`tabular.Collector` 对一次查询只产出一条证据，即使结果有多行。这样"查询编号 → 证据"是 1:1，核验失败时能唯一回溯到是哪条 SQL 出的问题。若拆成多条，"这个数从哪来"就要在多条证据里二次查找。
