package generate

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/Tencent/WeKnora/internal/report/doc"
	"github.com/Tencent/WeKnora/internal/report/fetch"
	"github.com/Tencent/WeKnora/internal/report/llm"
	"github.com/Tencent/WeKnora/internal/report/plan"
	"github.com/Tencent/WeKnora/internal/report/template"
	"github.com/Tencent/WeKnora/internal/report/verify"
)

// Generator 按模板生成一份完整报告。
type Generator struct {
	executor *fetch.Executor
	tables   []plan.Table
	llm      plan.Completer
}

// New 构造生成器。tables 是本次材料可用的表结构，llm 用于语义匹配与成文。
func New(executor *fetch.Executor, tables []plan.Table, llm plan.Completer) *Generator {
	return &Generator{executor: executor, tables: tables, llm: llm}
}

// Options 是报告的发布信息。
// 阶段标识。任务队列按这些值向用户展示"正在做什么"，
// 因此值是稳定的对外契约，不能随意改名。
const (
	StagePlanning   = "planning"
	StageFetching   = "fetching"
	StageGenerating = "generating"
	StageVerifying  = "verifying"
)

type Options struct {
	Title       string
	Period      string
	Region      string
	Publisher   string
	DataCutoff  string
	SourceFiles []string
	// OnProgress 汇报阶段进展，可为 nil。
	// done/total 表示当前阶段的完成度；total 为 0 表示阶段刚开始或不可量化。
	// 回调在 Run 的调用协程上同步执行，实现方不要做耗时操作。
	OnProgress  func(stage string, done, total int)
	LoadSection func(sectionID, input string) []doc.Block
	SaveSection func(sectionID, input string, blocks []doc.Block) error
}

// report 是回调的安全外壳：未设置回调时什么都不做。
func (o Options) report(stage string, done, total int) {
	if o.OnProgress != nil {
		o.OnProgress(stage, done, total)
	}
}

// Result 是一次生成的产出。
type Result struct {
	Document        doc.ReportDocument
	Plan            plan.Plan
	Values          map[string]float64
	Failures        []fetch.Failure
	Generated       int
	Skipped         int
	Problems        []verify.Problem
	PendingSections int
}

// Run 执行完整链路：取数计划 → 语义补全 → 执行 → 逐节成文 → 核验。
func (g *Generator) Run(
	ctx context.Context,
	tpl *template.Template,
	anchors *template.AnchorSet,
	opt Options,
) (Result, error) {
	if g.llm == nil {
		return Result{}, fmt.Errorf("generate: 缺少模型，无法成文")
	}

	// 1. 取数计划：规则先跑，未匹配的交给模型补
	opt.report(StagePlanning, 0, 0)
	p := plan.Build(tpl, anchors, g.tables)
	refined, err := plan.Refine(ctx, p, g.tables, g.llm)
	if err != nil {
		return Result{}, err
	}

	// 2. 执行取数
	opt.report(StageFetching, 0, 0)
	fr, err := g.executor.Run(ctx, refined)
	if err != nil {
		return Result{}, err
	}
	opt.report(StageFetching, len(refined.Fields), len(refined.Fields))

	// 3. 逐节成文
	blocks := make([]doc.Block, 0, len(tpl.Sections)*2)
	var generated, skipped, pendingSections int
	scopedTemplate := len(g.tables) > 0 && g.tables[0].TotalRegion != ""

	// 每处理完一节（含跳过）都推进一次进度，done 与 total 的语义是"节"，
	// 跳过的章节同样算处理完成——否则进度条会永远差一截。
	total := len(tpl.Sections)
	done := 0
	tick := func() {
		done++
		opt.report(StageGenerating, done, total)
	}

	for _, s := range tpl.Sections {
		if err := ctx.Err(); err != nil {
			return Result{}, fmt.Errorf("generate: 生成被中断: %w", err)
		}

		s.Title = strings.ReplaceAll(s.Title, "{{year}}", tpl.Vars["year"])
		// These chapters summarize the task's verified findings rather than
		// independently collecting another set of measures.
		conclusion := scopedTemplate && (s.ID == "sec_focus" || s.ID == "sec_recommendations") && len(fr.Values) != 0
		employment := scopedTemplate && tpl.ID == "employment"
		monitoringConclusion := conclusion && tpl.ID == "monitoring" && s.ID == "sec_focus"
		if !conclusion && !hasData(s, refined, fr) {
			blocks = append(blocks, doc.Block{
				Type: doc.BlockHeading, Level: s.Level, Text: s.Title,
			})
			blocks = append(blocks, doc.Block{Type: doc.BlockCallout, Tone: doc.ToneMissing, Text: omissionText(s, refined)})
			skipped++
			if scopedTemplate && !s.Optional {
				pendingSections++
			}
			tick()
			continue
		}

		in := compose(s, refined, fr)
		in.NarrativeOnly = scopedTemplate
		if conclusion && !employment && !monitoringConclusion {
			for _, field := range refined.Fields {
				if value, ok := fr.Get(field.Anchor, field.Key); ok {
					in.Available = append(in.Available, formatValue(field.Key, value, field.Unit))
					if len(in.Available) == 16 {
						break
					}
				}
			}
		}
		blocks = append(blocks, doc.Block{
			Type: doc.BlockHeading, Level: s.Level, Text: s.Title,
		})
		input := systemPrompt + "\x00" + in.prompt()
		var section []doc.Block
		if employment {
			section = employmentSection(s, refined, fr)
		} else if monitoringConclusion {
			section = monitoringFocus(fr)
		} else if opt.LoadSection != nil {
			section = opt.LoadSection(s.ID, input)
		}
		if len(section) == 0 {
			section, err = g.writeSection(ctx, in, 0)
			if err != nil {
				return Result{}, fmt.Errorf("generate: 章节 %s 成文失败: %w", s.ID, err)
			}
		}
		if scopedTemplate && !employment {
			blocks = append(blocks, metricTables(s, anchors, refined, fr)...)
		}
		blocks = append(blocks, section...)
		if scopedTemplate && len(in.Missing) > 0 {
			blocks = append(blocks, doc.Block{Type: doc.BlockCallout, Tone: doc.ToneWarning, Text: "以下指标待核验。" + strings.Join(in.Missing, "、") + "。"})
		}
		if len(in.Absent) > 0 {
			blocks = append(blocks, doc.Block{Type: doc.BlockCallout, Tone: doc.ToneMissing, Text: "选定材料未提供以下可选项。" + strings.Join(in.Absent, "、") + "。"})
		}
		degraded := false
		for _, block := range section {
			if block.Type == doc.BlockCallout && block.Tone == doc.ToneWarning {
				pendingSections++
				degraded = true
				break
			}
		}
		if opt.SaveSection != nil && !degraded && !employment && !monitoringConclusion {
			if err := opt.SaveSection(s.ID, input, section); err != nil {
				return Result{}, fmt.Errorf("generate: 保存章节 %s 检查点失败: %w", s.ID, err)
			}
		}
		generated++
		tick()
	}

	opt.report(StageVerifying, 0, 0)

	title := opt.Title
	if tpl.DocumentTitle != "" && (title == "" || title == tpl.Name) {
		title = tpl.DocumentTitle
	}
	d := doc.ReportDocument{
		SchemaVersion: doc.SchemaVersion,
		Title:         title,
		Metadata: doc.Metadata{
			Period:      opt.Period,
			Region:      opt.Region,
			Publisher:   opt.Publisher,
			TemplateID:  tpl.ID,
			SourceFiles: opt.SourceFiles,
		},
		Blocks:      blocks,
		GeneratedAt: "",
		DataCutoff:  opt.DataCutoff,
		Structured:  scopedTemplate,
	}

	if err := d.Validate(); err != nil {
		return Result{}, fmt.Errorf("generate: 报告结构不合法: %w", err)
	}

	// 4. 核验：正文数字对不上台账就删句，缺披露就自动补
	vr := verify.Verify(d, fr.Ledger)
	switch tpl.ID {
	case "monitoring", "employment", "bottom_line":
		vr.Document.Blocks = proseFromEvidence(vr.Document.Blocks, tpl.ID)
		if scopedTemplate {
			vr.Document.Blocks = append([]doc.Block{reportOpening(vr.Document)}, vr.Document.Blocks...)
		}
	}

	return Result{
		Document:        vr.Document,
		Plan:            refined,
		Values:          fr.Values,
		Failures:        fr.Failures,
		Generated:       generated,
		Skipped:         skipped,
		Problems:        vr.Problems,
		PendingSections: pendingSections,
	}, nil
}

func metricTables(s template.Section, anchors *template.AnchorSet, p plan.Plan, fr fetch.Result) []doc.Block {
	var tables []doc.Block
	for _, key := range s.Anchors {
		anchor, ok := anchors.Resolve(key)
		if !ok {
			continue
		}
		table := doc.Block{Type: doc.BlockTable, Headers: []string{anchor.Label, "数值", "单位"}}
		var details []doc.Block
		for _, field := range p.Fields {
			if field.Section != s.ID || field.Anchor != key {
				continue
			}
			if value, ok := fr.Get(key, field.Key); ok {
				table.Rows = append(table.Rows, []string{field.Key, metricNumber(value, field.Unit), field.Unit})
				table.RowEvidence = append(table.RowEvidence, fr.EvidenceIDs[key+"."+field.Key])
			}
			claim := key + "." + field.Key
			if result, ok := fr.Tables[claim]; ok {
				headers := append([]string(nil), result.Headers...)
				headers[0] = field.Key + " · " + headers[0]
				details = append(details, doc.Block{
					Type: doc.BlockTable, Headers: headers, Rows: result.Rows, ClaimKey: claim,
				})
			}
		}
		if len(table.Rows) > 0 {
			tables = append(tables, table)
		}
		tables = append(tables, details...)
	}
	return tables
}

// Split only the section that hit a budget. If it cannot be split further,
// preserve every verified value and explicitly flag the incomplete narrative.
func (g *Generator) writeSection(ctx context.Context, in sectionInput, depth int) ([]doc.Block, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	prompt := in.prompt()
	var body string
	err := llm.ErrContextBudget
	if llm.Fits(systemPrompt, prompt, 0) {
		body, err = g.llm.Complete(ctx, systemPrompt, prompt)
	}
	if err == nil {
		var paragraphs []doc.Block
		for _, line := range strings.Split(cleanBody(body, in.Title), "\n") {
			spans := splitSpans(line)
			if in.NarrativeOnly {
				kept := spans[:0]
				for _, span := range spans {
					valid := !strings.Contains(span.Text, "待核验") && !strings.Contains(span.Text, "材料未提供") && !strings.Contains(span.Text, "材料缺失")
					for _, number := range verify.ExtractNumbers(span.Text) {
						valid = valid && number.Exempt
					}
					if valid {
						kept = append(kept, span)
					}
				}
				spans = kept
			}
			if len(spans) > 0 {
				paragraphs = append(paragraphs, doc.Block{Type: doc.BlockParagraph, Spans: spans})
			}
		}
		if len(paragraphs) > 0 {
			return paragraphs, nil
		}
		if in.NarrativeOnly && strings.TrimSpace(body) != "" {
			return []doc.Block{{Type: doc.BlockCallout, Tone: doc.ToneWarning, Text: "本节正文以已核验的统计结果为准，补充分析待复核。"}}, nil
		}
		err = llm.ErrOutputLimit
	}
	if !errors.Is(err, llm.ErrContextBudget) && !errors.Is(err, llm.ErrOutputLimit) {
		return nil, err
	}
	if depth < 2 && len(in.Available) > 1 {
		left, right := in, in
		mid := len(in.Available) / 2
		left.Available, right.Available = in.Available[:mid], in.Available[mid:]
		first, err := g.writeSection(ctx, left, depth+1)
		if err != nil {
			return nil, err
		}
		second, err := g.writeSection(ctx, right, depth+1)
		return append(first, second...), err
	}
	blocks := []doc.Block{{
		Type: doc.BlockCallout, Tone: doc.ToneWarning,
		Text: "本节部分成文超过模型预算，以下保留已核验的指标。",
	}}
	if in.NarrativeOnly {
		return blocks, nil
	}
	for _, fact := range in.Available {
		label, value, _ := strings.Cut(fact, "：")
		blocks = append(blocks, doc.Block{Type: doc.BlockParagraph, Lead: label + "：", Spans: []doc.Span{{Text: value}}})
	}
	return blocks, nil
}

// omissionText 生成整节跳过时的披露文案。
//
// 模板的可选章节披露仅在没有取数计划时使用；失败的查询需标为待核验。
func omissionText(s template.Section, p plan.Plan) string {
	var missing []string
	onlyOptionalAbsence := true
	for _, f := range p.Fields {
		if f.Section == s.ID {
			missing = append(missing, f.Key)
			onlyOptionalAbsence = onlyOptionalAbsence && f.OptionalAbsence
		}
	}
	if len(missing) == 0 {
		if s.OmissionDisclosure != "" {
			return s.OmissionDisclosure
		}
		return "本节尚无可核验的来源或指标规则，待核验。"
	}
	if s.Optional {
		if onlyOptionalAbsence {
			return s.OmissionDisclosure
		}
		return fmt.Sprintf("本节专项台账及指标待核验（涉及 %s 等 %d 项）。",
			strings.Join(missing[:min(3, len(missing))], "、"), len(missing))
	}
	return fmt.Sprintf("本节尚未取得可核验数据（涉及 %s 等 %d 项指标），待核验。",
		strings.Join(missing[:min(3, len(missing))], "、"), len(missing))
}

// cleanBody 清理模型输出：去掉 Markdown 标记与重复的章节标题。
//
// 模型即使被要求「只输出正文」，仍常把标题再抄一遍，或给整段加粗。
// 这些标记直接进正文会变成可见的星号和井号。
func cleanBody(body, title string) string {
	lines := strings.Split(body, "\n")
	out := make([]string, 0, len(lines))
	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		t = strings.TrimLeft(t, "#")
		t = strings.TrimSpace(t)
		// 与章节标题相同（或带中文序号）的行是重复标题，丢弃
		if t == title || strings.HasSuffix(t, title) && len([]rune(t)) <= len([]rune(title))+4 {
			continue
		}
		t = strings.ReplaceAll(t, "**", "")
		out = append(out, t)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// splitSpans 把正文按句拆成多个 span。
//
// 核验的删除单位是 span。整段作为一个 span 时，只要其中一个数字对不上，
// 整段正文都会被移除——实测会让一整节只剩「本段包含无法溯源的数值」。
// 按句拆分后，有问题的句子单独消失，其余内容保留。
func splitSpans(text string) []doc.Span {
	var out []doc.Span
	var buf []rune
	flush := func() {
		if s := strings.TrimSpace(string(buf)); s != "" {
			out = append(out, doc.Span{Text: s})
		}
		buf = buf[:0]
	}
	for _, r := range text {
		if r == '\n' {
			flush()
			continue
		}
		buf = append(buf, r)
		if r == '。' || r == '！' || r == '？' || r == '；' {
			flush()
		}
	}
	flush()
	return out
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
