package plan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/Tencent/WeKnora/internal/report/llm"
)

// Completer 是一次文本补全的最小接口。
//
// 只声明「给系统提示与用户提示，拿回文本」这一件事，不绑定任何厂商 SDK：
// 本地 llama.cpp、vLLM、云端 OpenAI 兼容接口都能实现它，
// 测试里也可以塞一个返回固定 JSON 的假实现。
type Completer interface {
	Complete(ctx context.Context, system, user string) (string, error)
}

// refineBatchSize 是单次请求携带的字段数。
//
// 不一次问完：monitoring 模板有 300 多个字段，全塞进一次请求会让输出过长、
// 中途截断后整批作废。分批还能把失败的批次单独重试。
const refineBatchSize = 40

// Refine 用语义匹配补全规则未匹配到的字段。
//
// 规则匹配只认字符串包含关系，对「脱贫人口户数」↔「截至目前脱贫户数」
// 这类同义改写无能为力（实测覆盖率 0.65%）。这一步把剩余字段交给模型，
// 由它判断每个指标对应哪一列。
//
// 模型给出的映射必须通过校验：表和列都必须存在于本次输入。模型编造
// 列名是常见现象，直接拿去拼 SQL 会查出不存在的列——或者更糟，
// 拼到一个语义无关但存在的列上。
func Refine(ctx context.Context, p Plan, tables []Table, llm Completer) (Plan, error) {
	if llm == nil {
		return p, nil
	}

	// 只补 SQL 未匹配的字段；派生字段本来就查不了，材料缺失的也无从补起
	var pending []int
	for i, f := range p.Fields {
		if f.Method == MethodMissing && f.Reason == reasonNoColumn {
			pending = append(pending, i)
		}
	}
	if len(pending) == 0 {
		return p, nil
	}

	for start := 0; start < len(pending); start += refineBatchSize {
		end := start + refineBatchSize
		if end > len(pending) {
			end = len(pending)
		}
		if err := refineBatch(ctx, p, pending[start:end], tables, llm, 0); err != nil {
			return p, err
		}
	}
	return p, nil
}

func refineBatch(ctx context.Context, p Plan, batch []int, tables []Table, model Completer, depth int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	candidates := tables
	if p.Template == "monitoring" {
		names := make(map[string]bool)
		for _, idx := range batch {
			field := p.Fields[idx]
			name := monitoringSourceSheet(field.Anchor, field.Key)
			if name == "" {
				names = nil
				break
			}
			names[name] = true
		}
		var matching []Table
		for _, table := range tables {
			if names[table.Sheet] {
				matching = append(matching, table)
			}
		}
		if len(matching) > 0 {
			candidates = matching
		}
	}
	req := buildPrompt(p.Fields, batch, candidates)
	var raw string
	err := llm.ErrContextBudget
	if llm.Fits(systemPrompt, req, 0) {
		raw, err = model.Complete(ctx, systemPrompt, req)
	}
	if errors.Is(err, llm.ErrContextBudget) || errors.Is(err, llm.ErrOutputLimit) {
		if len(batch) > 1 && depth < 2 {
			mid := len(batch) / 2
			if err := refineBatch(ctx, p, batch[:mid], tables, model, depth+1); err != nil {
				return err
			}
			return refineBatch(ctx, p, batch[mid:], tables, model, depth+1)
		}
		for _, idx := range batch {
			p.Fields[idx].Reason = "语义匹配达到模型预算，字段待核验"
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("plan: 语义匹配调用失败: %w", err)
	}
	mappings, err := parseMappings(raw)
	if err != nil {
		return fmt.Errorf("plan: 语义匹配输出无法解析: %w", err)
	}
	for _, idx := range batch {
		p.Fields[idx].Reason = "语义匹配未返回可核验映射，字段待核验"
	}
	applyMappings(p.Fields, batch, mappings, indexColumns(candidates))
	return nil
}

// reasonNoColumn 是「规则匹配没找到列」的统一原因文本，
// 只有这类缺失值得送去做语义匹配。
const reasonNoColumn = "材料中未找到与该指标对应的数值列"

const systemPrompt = `你是数据映射助手。任务：判断每个业务指标能否对应到表格中的某一列。

输出要求：对每个编号都必须给出结论，一个都不能漏。
- 能映射：给出 table 和 column
- 不能映射：column 留空字符串，并在 reason 里说明原因

宁可留空，不可硬配。以下都是真实出现过的错误，必须避免：
- 把「行政村数」映射到「户数」——一个是村的数量，一个是户的数量
- 把「已消除风险户数」映射到「监测对象户数」——表里没有风险消除列时必须留空
- 把「边缘易致贫户数」映射到「脱贫户数」——不同人群
- 把「上年末脱贫户数」映射到「截至目前脱贫户数」——不同时间点
- 把「去重户数」映射到任一单群体户数——去重是并集

限定词必须能在列名里找到落点。指标名里出现下列限定词时，
列名必须同样带有对应表述，否则视为映射不上：
- 时间限定：「今年」「当年」「上年末」「6个月以内」「2年以上」
- 口径限定：「含兜底保障」「剔除兜底」「去重」
- 人群限定：「边缘易致贫」「脱贫不稳定」「突发严重困难」「整户」

例如「含兜底保障已消除风险户数」不能映射到「已消除风险户数」——
两者口径不同，前者含兜底保障户，后者不含。表里没有专门列时留空。

列名必须是给定表结构里真实存在的，不要编造。文本列（行政区名、统计期等）不能作为取数目标。

只输出 JSON，不要解释文字，不要代码块标记：
{"results":[{"id":1,"table":"k_d1","column":"截至目前脱贫户数"},{"id":2,"column":"","reason":"表内无对象村数相关列"}]}`

// buildPrompt 构造用户提示：本批指标的编号、名称、单位，以及全部表结构。
func buildPrompt(all []FieldPlan, batch []int, tables []Table) string {
	var b strings.Builder

	b.WriteString("## 待映射指标\n")
	for n, idx := range batch {
		f := all[idx]
		b.WriteString(fmt.Sprintf("%d. %s", n+1, f.Key))
		if f.Unit != "" {
			b.WriteString("（单位：" + f.Unit + "）")
		}
		if f.Anchor != "" {
			b.WriteString("［所属：" + f.Anchor + "］")
		}
		b.WriteString("\n")
	}

	b.WriteString("\n## 表结构\n")
	for _, t := range tables {
		sheet := t.Sheet
		if sheet == "" {
			sheet = t.Table
		}
		b.WriteString(fmt.Sprintf("\n表 %s（%s）\n", t.Table, sheet))
		for _, c := range t.Columns {
			b.WriteString(fmt.Sprintf("  - %s (%s)\n", c.Name, c.Kind))
		}
	}
	return b.String()
}

// mapping 是模型返回的一条结论。column 为空表示明确判定「映射不上」。
type mapping struct {
	ID     int    `json:"id"`
	Table  string `json:"table"`
	Column string `json:"column"`
	Reason string `json:"reason"`
}

type mappingEnvelope struct {
	Results []mapping `json:"results"`
	// Mappings 兼容旧格式，避免模型改用字段名时整批作废
	Mappings []mapping `json:"mappings"`
}

// all 返回本批的全部结论，不区分字段名。
func (e mappingEnvelope) all() []mapping {
	if len(e.Results) > 0 {
		return e.Results
	}
	return e.Mappings
}

// fenceRe 匹配 ```json ... ``` 代码块。模型即使被要求直接输出 JSON，
// 也常会加上代码块标记。
var fenceRe = regexp.MustCompile("(?s)```(?:json)?\\s*(.*?)```")

// parseMappings 从模型输出中提取映射。
func parseMappings(raw string) ([]mapping, error) {
	text := strings.TrimSpace(raw)
	if m := fenceRe.FindStringSubmatch(text); len(m) == 2 {
		text = strings.TrimSpace(m[1])
	}

	// 截取最外层花括号，容忍前后残余文字
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return nil, fmt.Errorf("未找到 JSON 对象，原始输出前 120 字符: %.120s", raw)
	}
	text = text[start : end+1]

	var env mappingEnvelope
	if err := json.Unmarshal([]byte(text), &env); err != nil {
		return nil, fmt.Errorf("JSON 解析失败: %w，原文: %.200s", err, text)
	}
	return env.all(), nil
}

// indexColumns 建立「表名 → 列名集合」索引，用于校验模型输出。
func indexColumns(tables []Table) map[string]map[string]bool {
	out := make(map[string]map[string]bool, len(tables))
	for _, t := range tables {
		cols := make(map[string]bool, len(t.Columns))
		for _, c := range t.Columns {
			if isNumeric(c.Kind) {
				cols[c.Name] = true
			}
		}
		out[t.Table] = cols
	}
	return out
}

// applyMappings 把校验通过的映射写回字段计划。
//
// column 为空的条目是模型明确判定的「映射不上」，保持 missing 并记录
// 模型给出的原因；表和列对不上的条目视为编造，直接丢弃。
func applyMappings(fields []FieldPlan, batch []int, ms []mapping, valid map[string]map[string]bool) {
	for _, m := range ms {
		if m.ID < 1 || m.ID > len(batch) {
			continue
		}
		idx := batch[m.ID-1]
		f := &fields[idx]

		if strings.TrimSpace(m.Column) == "" {
			if m.Reason != "" {
				f.Reason = "语义匹配未找到对应列：" + m.Reason
			}
			continue
		}

		cols, ok := valid[m.Table]
		if !ok || !cols[m.Column] {
			continue
		}
		if violatesQualifier(f.Key, m.Column) {
			f.Reason = "语义匹配给出的列缺少指标限定词（如「今年」「含兜底」「去重」），已拒绝"
			continue
		}

		f.Method = MethodSQL
		f.Table = m.Table
		f.Column = m.Column
		f.Reason = ""
		f.SQL = fmt.Sprintf(`SELECT SUM(%s) AS value FROM %s`,
			quoteIdent(m.Column), quoteIdent(m.Table))
	}
}
