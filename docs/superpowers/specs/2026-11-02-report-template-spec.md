# 报告模板规范 v1

| 项 | 内容 |
|---|---|
| 对应任务 | S1-5 |
| 状态 | 待评审 |
| 产物 | `config/report_templates/{monitoring,employment,bottom_line}.yaml` |
| 校验结果 | 3 份模板、23 章节、21 指标、25 锚点，结构校验 PASS |
| 上游 | `2026-11-02-report-contracts.md`（契约 v1） |

---

## 一、为什么模板是 YAML，不是代码

参考项目把每个模板写成 Python 类（260–335 行），因为它的模板与取数逻辑焊在一起。我们不做同样的选择，原因有三：

1. **模板是内容，不是逻辑。** 23 个章节的结构、指标、写作规范，全部是业务知识，不含算法。
2. **换模板不该改代码。** 客户换行业、改口径、加章节，应该由业务方改一个 YAML，而不是提需求等排期。
3. **可校验。** YAML 能写结构校验（本文第五节），Python 类只能靠跑起来才发现问题。

代价：模板里的动态部分（已核验数据）必须显式声明成 `anchors`，不能像 f-string 那样随手拼。这是刻意的约束——**拼接会把业务知识重新埋回代码里**。

---

## 二、字段说明

### 2.1 顶层

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `id` | string | 是 | 模板唯一标识，与文件名一致 |
| `name` | string | 是 | 中文名，展示用 |
| `version` | int | 是 | 模板版本，内容变更时递增 |
| `export_template` | string | 是 | 版式标识：`monitoring` / `periodic` / `thematic` |
| `source_template` | string | 否 | 原始 Word 文件名，便于回溯 |
| `target_docx` | string | 是 | 渲染时使用的 docx 底版 |
| `vars` | map | 否 | 模板变量，如 `year: 2026` |
| `sections` | array | 是 | 章节列表，有序 |
| `indicators` | array | 是 | 指标列表，可跨章节 |

### 2.2 section

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `id` | string | 是 | 唯一，`sec_` 前缀 |
| `title` | string | 是 | **不带序号**。序号由渲染器按 level 生成（契约 V8） |
| `level` | int | 是 | 1 / 2 / 3 |
| `style_role` | string | 是 | 对应 docx 模板的段落角色，如 `heading1` |
| `evidence` | string | 是 | `mixed` / `document_only` / `sql_only`，用于来源类型校验（契约 4.3） |
| `required_metrics` | array | 否 | 本节必须交代的指标，用于完整性核验 |
| `optional` | bool | 否 | 数据缺失时可整节跳过，默认 false |
| `omission_disclosure` | string | 否 | `optional: true` 时的标准披露文案 |
| `guideline` | string | 是 | **写作规范**，进入撰写阶段的提示词 |
| `anchors` | array | 否 | 需要注入的已核验数据块 |

### 2.3 indicator

| 字段 | 类型 | 必填 | 说明 |
|---|---|---|---|
| `key` | string | 是 | 与契约中的 `metric_ref` 对应 |
| `label` | string | 是 | 中文名 |
| `section` | string | 是 | 所属章节 **id**（不是标题，避免标题改动后失联） |
| `patterns` | array | 是 | 判定"材料里有没有这个指标"的正则，作用于列名与表名拼接文本 |

---

## 三、与源项目的转换规则

四类改动，每一类都有原因。

### 3.1 标题去掉手写序号

| 源 | 转换后 |
|---|---|
| `title="一、总体情况"` | `title: 总体情况` + `level: 1` |

原因：契约 V8。模型天然爱写"一、"，如果结构里也带序号，渲染时会变成"一、一、总体情况"。

### 3.2 f-string 数据剥离为 anchors

源项目的写作规范里混着运行时数据：

```python
writing_guidelines=("...帮扶消除、自然消除规模与占比..."
    + f"（已核验基准：帮扶消除{elim.get('帮扶消除户数')}户...）")
```

转换后：

```yaml
guideline: |
  ...帮扶消除、自然消除规模与占比...
anchors:
  - elimination_bundle
```

原因：如果照搬，`guideline` 里会塞满变量引用，业务方永远改不了。剥离后 `guideline` 是纯文本资产，`anchors` 是取数契约，两者独立演进。

### 3.3 年份参数化

源：`title="五、2026年以来新识别监测对象比对情况"`

转换后：

```yaml
vars:
  year: 2026
sections:
  - title: "{{year}} 年以来新识别监测对象比对情况"
```

原因：硬编码年份的模板，第二年就不能用了。

### 3.4 公文措辞逐字保留

就业模板第四、五节的 `omission_disclosure` 是推敲过的公文表述，原文明确要求"严禁输出括号占位符或跳过字眼"。这类文案转录时**一字不改**，改一个字都可能破坏公文的语感。

---

## 四、锚点词汇表

锚点是"取数结果"到"写作规范"的接口。25 个锚点分布如下：

| 模板 | 锚点 | 数量 |
|---|---|---|
| monitoring | `overview_bundle`、`population_bundle`、`identification_bundle`、`elimination_bundle`、`uneliminated_time_dist`、`high_uneliminated_villages`、`risks_total`、`risks_uneliminated`、`risks_newly_identified`、`measures_total_all`、`unelim_assistance`、`new_assistance`、`income_distribution` | 13 |
| employment | `labor_employment_bundle`、`employment_risk_bundle`、`public_post_bundle`、`workshop_bundle`、`yulu_bundle` | 5 |
| bottom_line | `bottom_line_overview_bundle`、`poverty_population_bundle`、`monitor_objects_bundle`、`deduplicated_bundle`、`new_identified_bundle`、`uneliminated_bundle`、`added_low_income_bundle` | 7 |

### 4.1 锚点数据结构（示例）

每个锚点是一个扁平的键值集合，键名固定，供 `guideline` 插值与核验使用。

```yaml
# elimination_bundle
帮扶消除户数: 1234
帮扶消除人数: 2890
帮扶消除占已消除人数比: "12.3%"
自然消除户数: 456
自然消除人数: 1023
自然消除占已消除人数比: "4.1%"
今年各月消除风险明细: "1月 120 户；2月 98 户；……"
消除率65%以下县区数: 3
消除率最低县区: "某某县（52.1%）"
消除率65%至70%县区数: 5
消除率70%至75%县区数: 8
消除率75%以上县区数: 12
消除率最高县区: "某某区（88.6%）"
消除率前3设区市: "A市、B市、C市"
消除率后3设区市: "X市、Y市、Z市"
```

约定三条：

1. **值一律为字符串或数字**，不嵌套对象。嵌套会让提示词拼接复杂化。
2. **缺失的键直接不出现**，不要给 `null` 或空串占位——取不到就是取不到，由核验器判定。
3. **百分比值保留百分号**，与正文表述一致，避免显示时再转换。

### 4.2 完整锚点字段表

> 2026-11-03 已产出：`config/report_anchors.yaml`

**路径与最初的计划不同**：原定放在 `config/report_templates/anchors.yaml`，但 `template.Load` 会把模板目录下所有 `.yaml` 当作模板解析，锚点文件会被误判为不合法模板。改为放在同级目录 `config/report_anchors.yaml`。

**规模**：25 个锚点、539 个字段（含分类展开）、3 个可复用字段组。

字段名不是自造的，全部取自参考项目 `metric_engine.py` 的实际取值口径（如「四类人员户占比」「整户低保占总户数比」）。那些名称是业务方审核过的表述，换成自造名称会让报告与存量材料对不上。11 类致贫风险与 14 类帮扶措施的类别清单同样来自该文件，是政策口径而非数据推断。

**三处结构决策**：

1. **字段组复用**。「民政比对组」被 5 个锚点共用（脱贫户 / 监测对象 / 去重后 / 新识别 / 未消除），34 个字段只定义一次。否则同一套口径要写 5 遍，改一处必漏四处。

2. **分类组表达二维数据**。11 类风险 × (户数, 人数, 户占比)、14 类措施 × (户数, 户占比)，用 `categories` + `per_category` 表达，而不是把 33 个字段名逐个列出。类别清单同时充当校验依据——报告里若只写了 9 类风险，可以直接判为不完整。

3. **`derived: true` 标记派生字段**（46 个）。这些数不能直接查，必须由其他字段计算（如「四类人员户占比 = 涉及户数 / 总户数」）。取数时如果对派生字段发 SQL，会得到 NULL；核验时如果按直接查得的数值比对，会全部对不上。

其余两条约定不变：值一律扁平、缺失的键直接不出现。

---

## 五、模板校验规则

以下规则建议做成启动时校验（类似 `config/prompt_templates` 的加载校验），模板不合法则拒绝启动该模板，不影响其它模板。

| 编号 | 规则 |
|---|---|
| T1 | `id` 与文件名一致 |
| T2 | `section.id` 全局唯一 |
| T3 | `section.level ∈ {1,2,3}` |
| T4 | 首个 section 的 `level` 必须为 1 |
| T5 | `title` 不以中文序号开头（契约 V8） |
| T6 | `guideline` 非空 |
| T7 | `indicator.section` 必须存在于 sections |
| T8 | `indicator.patterns` 中每个正则必须可编译 |
| T9 | `optional: true` 的 section 必须有 `omission_disclosure` |
| T10 | `anchors` 中的名称必须在锚点词汇表中登记 |

T10 是防止拼写错误的唯一手段——`elimination_bundle` 写成 `elimination_bundel`，如果不校验，只会在运行时表现为"数据没注入"，很难排查。

---

## 六、三份模板概览

| 模板 | 章节 | 指标 | 可选节 | 版式 |
|---|---|---|---|---|
| `monitoring` 周监测分析报告 | 9 | 8 | 1（三线预警） | monitoring.docx |
| `employment` 就业分析报告 | 7 | 5 | 2（帮扶车间、雨露计划） | periodic.docx |
| `bottom_line` 兜底保障分析报告 | 7 | 8 | 0 | thematic.docx |

三份模板共用 `periodic.docx` / `monitoring.docx` 两套版式。版式的具体样式由 S3-2《docx 版式规范》确定。

---

## 七、待确认

| 编号 | 事项 | 建议 |
|---|---|---|
| Q4 | 锚点字段表是否按本文 4.2 的安排，推迟到 S2 产出 `anchors.yaml` | 建议推迟。S1 只需冻结结构与约定，字段随取数实现落地更准确 |
| Q5 | `monitoring.yaml` 中第六节「14 项帮扶措施」与第五节「11 类致贫风险」的具体分类清单，是否要写进模板 | 建议不写进模板，改为在 `anchors` 中由数据驱动。分类清单是数据属性，写进模板会随政策调整而腐坏 |
