package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Tencent/WeKnora/internal/report/doc"
	"github.com/Tencent/WeKnora/internal/report/fetch"
	"github.com/Tencent/WeKnora/internal/report/generate"
	"github.com/Tencent/WeKnora/internal/report/llm"
	"github.com/Tencent/WeKnora/internal/report/plan"
	"github.com/Tencent/WeKnora/internal/report/render"
	"github.com/Tencent/WeKnora/internal/report/render/docx"
	"github.com/Tencent/WeKnora/internal/report/render/pdf"
	"github.com/Tencent/WeKnora/internal/report/source/tabular"
	"github.com/Tencent/WeKnora/internal/report/template"
)

// pipelineRunner 是真实链路：解析 → 取数 → 成文 → 核验 → 渲染。
type pipelineRunner struct {
	templates    map[string]*template.Template
	anchors      *template.AnchorSet
	llm          plan.Completer
	fonts        pdf.Fonts
	referenceDir string
	pdfConverter string
}

func newPipelineRunner(tpls map[string]*template.Template, anchors *template.AnchorSet, cfg Config) runner {
	return &pipelineRunner{
		templates: tpls,
		anchors:   anchors,
		llm: llm.NewWith(llm.Options{
			BaseURL: cfg.LLMBaseURL,
			Model:   cfg.LLMModel,
			Timeout: cfg.LLMTimeout,
		}),
		fonts:        pdf.Fonts{Body: cfg.FontBody, Head: cfg.FontHead},
		referenceDir: cfg.ReferenceDir,
		pdfConverter: cfg.PDFConverter,
	}
}

func (p *pipelineRunner) Run(
	ctx context.Context, job Job, dir string,
	progress func(stage string, done, total int),
) (Stats, []Artifact, error) {
	var stats Stats
	tpl, ok := p.templates[job.Request.TemplateID]
	if !ok {
		return stats, nil, fmt.Errorf("报告模板 %q 不存在", job.Request.TemplateID)
	}
	if job.RetryExports {
		if frozen, err := readCompiledReport(dir, job.Revision); err == nil {
			return p.renderReport(ctx, job, dir, tpl, frozen, progress)
		} else if job.Revision > 1 {
			return stats, nil, fmt.Errorf("读取已保存的报告修订版失败: %w", err)
		}
	}

	// 每个任务一个独立库文件：表名按任务号生成，任务之间不会撞车，
	// 任务结束随目录一起清理。
	store, err := tabular.NewStore(filepath.Join(dir, "db"), tabular.Options{})
	if err != nil {
		return stats, nil, fmt.Errorf("初始化取数库失败: %w", err)
	}
	defer func() { _ = store.Close() }()

	region := strings.TrimSpace(job.Request.Region)
	scopedTemplate := job.Request.TemplateID == "monitoring" || job.Request.TemplateID == "employment" || job.Request.TemplateID == "bottom_line"
	tables := make([]plan.Table, 0, 32)
	regions := make(map[string]bool)
	sources := make(map[string]tabular.Ref)
	for i, f := range job.Files {
		ref := tabular.Ref{TenantID: job.TenantID, KnowledgeID: fmt.Sprintf("%s-%d", job.ID, i+1)}
		res, err := store.Ensure(ctx, ref, tabular.Source{
			Path: f.Path, FileType: f.Ext, SHA256: f.SHA256, DisplayName: f.Name,
			PreserveTotals: scopedTemplate,
		})
		if err != nil {
			return stats, nil, fmt.Errorf("解析材料「%s」失败: %w", f.Name, err)
		}
		for _, t := range res.Tables {
			cols := make([]plan.Column, 0, len(t.Columns))
			for _, c := range t.Columns {
				cols = append(cols, plan.Column{Name: c.Name, Kind: string(c.Kind)})
			}
			table := plan.Table{Table: t.Table, Sheet: t.Sheet, Columns: cols, TotalRegions: t.TotalRegions}
			for _, name := range t.TotalRegions {
				regions[name] = true
			}
			tables = append(tables, table)
			sources[t.Table] = ref
		}
	}
	stats.Tables = len(tables)
	if len(tables) == 0 {
		return stats, nil, fmt.Errorf("材料里没有可用的数据表，请检查文件内容")
	}
	if scopedTemplate {
		if region == "" && len(regions) == 1 {
			for name := range regions {
				region = name
			}
		}
		if region == "" || !regions[region] {
			return stats, nil, fmt.Errorf("无法确认本期材料的省级合计口径，请核对所选文件和地区")
		}
		for i := range tables {
			tables[i].TotalRegion = region
		}
	}
	progress("parsing", 1, 1)

	g := generate.New(fetch.NewForSources(tabular.NewCollector(store), sources), tables, p.llm)
	res, err := g.Run(ctx, tpl, p.anchors, generate.Options{
		Title:       job.Request.Title,
		Period:      job.Request.Period,
		Region:      region,
		Publisher:   job.Request.Publisher,
		DataCutoff:  job.Request.DataCutoff,
		SourceFiles: job.SourceFiles,
		OnProgress:  progress,
		LoadSection: func(id, input string) []doc.Block { return loadSection(dir, id, input) },
		SaveSection: func(id, input string, blocks []doc.Block) error {
			return saveSection(dir, id, input, blocks)
		},
	})
	if err != nil {
		return stats, nil, err
	}

	stats.FieldsSQL = len(res.Plan.ByMethod(plan.MethodSQL))
	stats.FieldsDerived = len(res.Plan.ByMethod(plan.MethodDerived))
	stats.FieldsMissing = len(res.Plan.ByMethod(plan.MethodMissing))
	var unresolved int
	for _, field := range res.Plan.ByMethod(plan.MethodMissing) {
		if !field.OptionalAbsence {
			unresolved++
		}
	}
	stats.Sections = res.Generated
	stats.SectionsSkipped = res.Skipped
	stats.Problems = len(res.Problems)
	stats.FieldsFailed = len(res.Failures)
	stats.SectionsPending = res.PendingSections
	stats.NeedsReview = stats.SectionsPending > 0 ||
		scopedTemplate && (unresolved > 0 || stats.FieldsFailed > 0 || stats.Problems > 0)
	if stats.NeedsReview {
		res.Document.Blocks = append([]doc.Block{{
			Type: doc.BlockCallout, Tone: doc.ToneWarning,
			Text: "待核验稿。部分指标或章节仍需核查。",
		}}, res.Document.Blocks...)
	}

	frozen := compiledReport{Document: res.Document, Stats: stats}
	if err := saveCompiledReport(dir, job.Revision, frozen); err != nil {
		return stats, nil, fmt.Errorf("保存核验稿失败: %w", err)
	}
	return p.renderReport(ctx, job, dir, tpl, frozen, progress)
}

func (p *pipelineRunner) renderReport(ctx context.Context, job Job, dir string, tpl *template.Template, frozen compiledReport, progress func(string, int, int)) (Stats, []Artifact, error) {
	stats := frozen.Stats
	progress("rendering", 0, 0)
	outDir := filepath.Join(dir, artifactDir(job.Revision))
	if err := os.MkdirAll(outDir, 0o750); err != nil {
		return stats, nil, fmt.Errorf("创建产物目录失败: %w", err)
	}

	base := safeFileName(job.Request.Title)
	if stats.NeedsReview {
		base += "（待核验）"
	}
	artifacts := make([]Artifact, 0, len(job.Request.Formats))
	var word []byte
	var wordErr error
	if p.referenceDir != "" {
		word, wordErr = docx.RenderReference(frozen.Document, p.referenceDir, tpl.ExportTemplate)
	}
	for _, format := range job.Request.Formats {
		if err := ctx.Err(); err != nil {
			return stats, artifacts, err
		}
		var data []byte
		var err error
		var name string
		switch format {
		case FormatDocx:
			if p.referenceDir != "" {
				data, err = word, wordErr
			} else {
				data, err = docx.RenderWith(frozen.Document, render.DefaultStyle)
			}
			name = base + ".docx"
		case FormatPDF:
			if p.referenceDir != "" && p.pdfConverter != "" {
				err = wordErr
				if err == nil {
					data, err = pdf.ConvertDOCX(ctx, p.pdfConverter, outDir, word)
				}
			} else {
				data, err = pdf.Render(frozen.Document, render.DefaultStyle, p.fonts)
			}
			name = base + ".pdf"
		default:
			return stats, nil, fmt.Errorf("不支持的输出格式 %q", format)
		}
		if err != nil {
			stats.ExportsFailed = append(stats.ExportsFailed, format)
			continue
		}
		if !validReportArtifact(format, data) {
			stats.ExportsFailed = append(stats.ExportsFailed, format)
			continue
		}
		if err := writeAtomic(filepath.Join(outDir, format), data); err != nil {
			stats.ExportsFailed = append(stats.ExportsFailed, format)
			continue
		}
		artifacts = append(artifacts, Artifact{
			Format: format, Name: name, Size: int64(len(data)),
		})
	}
	if len(artifacts) == 0 {
		return stats, nil, fmt.Errorf("报告导出失败（%s）", strings.Join(stats.ExportsFailed, "、"))
	}
	manifest, err := json.Marshal(artifacts)
	if err != nil {
		return stats, nil, err
	}
	if err := writeAtomic(filepath.Join(outDir, "artifacts.json"), manifest); err != nil {
		return stats, nil, err
	}
	return stats, artifacts, nil
}

func validReportArtifact(format string, data []byte) bool {
	if format == FormatPDF {
		return bytes.HasPrefix(data, []byte("%PDF-")) && bytes.HasSuffix(bytes.TrimSpace(data), []byte("%%EOF"))
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return false
	}
	for _, f := range z.File {
		if f.Name == "word/document.xml" && f.UncompressedSize64 > 0 {
			return true
		}
	}
	return false
}

// safeFileName 把报告标题转成可做文件名的字符串。
//
// 目录分隔符、引号、冒号在下载时会被客户端当作路径或非法字符，
// 统一替换成下划线；中文保持原样——这是给用户看的文件名。
func safeFileName(title string) string {
	const fallback = "分析报告"
	s := strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, strings.TrimSpace(title))
	s = strings.TrimSpace(s)
	if s == "" {
		return fallback
	}
	if runes := []rune(s); len(runes) > 80 {
		s = string(runes[:80])
	}
	return s
}
