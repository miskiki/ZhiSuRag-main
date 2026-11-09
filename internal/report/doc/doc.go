// Package doc 定义分析报告的文档结构与校验规则。
//
// 本包是报告契约 v1（docs/superpowers/specs/2026-11-02-report-contracts.md
// 第二节）的实现。设计原则有三条：报告是可复算的（每个数字可定位到证据）、
// 结构先于样式（模型只产出结构，不碰版式）、缺失也是一种结论。
//
// 只声明四种 block 是刻意的：每多一种，渲染器（docx / pdf / 前端）与核验器
// 都要多一条分支。第一版能表达"标题 + 正文 + 表格 + 说明"就够。
package doc

import (
	"fmt"
	"strings"
)

// SchemaVersion 当前文档结构版本，与契约 v1 对应。
const SchemaVersion = "1"

// BlockType 是正文块的类型。
type BlockType string

const (
	BlockHeading   BlockType = "heading"
	BlockParagraph BlockType = "paragraph"
	BlockTable     BlockType = "table"
	BlockCallout   BlockType = "callout"
)

// CalloutTone 说明块的语气。missing 在渲染时必须有明显视觉区分，
// 不可与正文同样式——它表达的是"这部分因为没数据而没写"。
type CalloutTone string

const (
	ToneInfo    CalloutTone = "info"
	ToneWarning CalloutTone = "warning"
	ToneMissing CalloutTone = "missing"
)

// IndicatorStatus 是指标的取值状态。
type IndicatorStatus string

const (
	StatusValued  IndicatorStatus = "valued"
	StatusMissing IndicatorStatus = "missing"
	StatusPartial IndicatorStatus = "partial"
)

// ReportDocument 是一份完整的分析报告。
type ReportDocument struct {
	SchemaVersion string      `json:"schema_version"`
	Title         string      `json:"title"`
	Metadata      Metadata    `json:"metadata"`
	Blocks        []Block     `json:"blocks"`
	Indicators    []Indicator `json:"indicators,omitempty"`
	GeneratedAt   string      `json:"generated_at"`
	DataCutoff    string      `json:"data_cutoff,omitempty"`
	// Structured documents are assembled from bounded, independently validated blocks.
	Structured bool `json:"structured,omitempty"`
}

// Metadata 是发布信息。
type Metadata struct {
	Period      string   `json:"period,omitempty"`
	Region      string   `json:"region,omitempty"`
	Publisher   string   `json:"publisher,omitempty"`
	TemplateID  string   `json:"template_id,omitempty"`
	SourceFiles []string `json:"source_files"`
}

// Block 是正文块。字段按类型取用，未用到的保持零值。
type Block struct {
	Type BlockType `json:"type"`

	// —— heading ——
	Level int    `json:"level,omitempty"`
	Text  string `json:"text,omitempty"`

	// —— paragraph ——
	Lead  string `json:"lead,omitempty"`
	Spans []Span `json:"spans,omitempty"`

	// —— paragraph / table ——
	ClaimKey string `json:"claim_key,omitempty"`

	// —— table ——
	Headers []string   `json:"headers,omitempty"`
	Rows    [][]string `json:"rows,omitempty"`
	Caption string     `json:"caption,omitempty"`
	// RowEvidence identifies the scalar for each metric, value, unit row.
	RowEvidence []string `json:"row_evidence,omitempty"`

	// —— callout ——
	Tone CalloutTone `json:"tone,omitempty"`
}

// Span 是段落的最小可溯源单元。
type Span struct {
	Text        string `json:"text"`
	Bold        bool   `json:"bold,omitempty"`
	MetricRef   string `json:"metric_ref,omitempty"`
	EvidenceRef string `json:"evidence_ref,omitempty"`
}

// Indicator 是本次报告涉及的指标及其取值状态。
type Indicator struct {
	Key    string          `json:"key"`
	Label  string          `json:"label"`
	Status IndicatorStatus `json:"status"`
	Unit   string          `json:"unit,omitempty"`
	Value  *float64        `json:"value,omitempty"`
	Note   string          `json:"note,omitempty"`
}

// maxTotalChars 是正文总字符上限（契约 V5）。
const maxTotalChars = 100000

// Validate 执行契约 2.7 节的硬约束 V1-V8。
// 违反任意一条都拒收——带病文档进入渲染或导出，问题只会更晚暴露。
func (d ReportDocument) Validate() error {
	if d.SchemaVersion != SchemaVersion {
		return fmt.Errorf("doc: schema_version 必须为 %q，实际 %q", SchemaVersion, d.SchemaVersion)
	}
	if strings.TrimSpace(d.Title) == "" || len([]rune(d.Title)) > 300 {
		return fmt.Errorf("doc: 标题为空或超过 300 字符")
	}
	if hasManualOrdinal(d.Title) {
		return fmt.Errorf("doc: 报告标题 %q 含手写序号，序号由渲染器生成（V8）", d.Title)
	}
	if len(d.Metadata.SourceFiles) == 0 {
		return fmt.Errorf("doc: metadata.source_files 至少一项")
	}
	if len(d.Blocks) == 0 {
		return fmt.Errorf("doc: blocks 为空（V1）")
	}

	total := 0
	hasContent := false
	firstHeadingSeen := false
	indicatorByKey := make(map[string]Indicator, len(d.Indicators))
	for _, ind := range d.Indicators {
		indicatorByKey[ind.Key] = ind
	}

	for i, b := range d.Blocks {
		before := total
		switch b.Type {
		case BlockHeading:
			if b.Level < 1 || b.Level > 3 {
				return fmt.Errorf("doc: 第 %d 块 heading level=%d，必须在 1-3（V2）", i+1, b.Level)
			}
			if !firstHeadingSeen {
				if b.Level != 1 {
					return fmt.Errorf("doc: 首个标题必须是一级（V2）")
				}
				firstHeadingSeen = true
			}
			if hasManualOrdinal(b.Text) {
				return fmt.Errorf("doc: 第 %d 块标题 %q 含手写序号（V8）", i+1, b.Text)
			}
			total += len([]rune(b.Text))
		case BlockParagraph:
			hasContent = true
			if len(b.Spans) == 0 {
				return fmt.Errorf("doc: 第 %d 块段落缺少 spans（V3）", i+1)
			}
			for j, sp := range b.Spans {
				if strings.TrimSpace(sp.Text) == "" {
					return fmt.Errorf("doc: 第 %d 块第 %d 个 span 为空白（V3）", i+1, j+1)
				}
				if sp.MetricRef != "" {
					if _, ok := indicatorByKey[sp.MetricRef]; !ok {
						return fmt.Errorf("doc: 第 %d 块 span 的 metric_ref %q 不存在（V6）", i+1, sp.MetricRef)
					}
				}
				total += len([]rune(sp.Text))
			}
			total += len([]rune(b.Lead))
		case BlockTable:
			hasContent = true
			if len(b.RowEvidence) != 0 && (len(b.Headers) != 3 || len(b.RowEvidence) != len(b.Rows)) {
				return fmt.Errorf("doc: 第 %d 块指标表与逐行证据不匹配", i+1)
			}
			if len(b.Headers) == 0 || len(b.Headers) > 50 {
				return fmt.Errorf("doc: 第 %d 块表格列数必须在 1-50（V4）", i+1)
			}
			for r, row := range b.Rows {
				if len(row) != len(b.Headers) {
					return fmt.Errorf("doc: 第 %d 块表格第 %d 行有 %d 列，与表头 %d 列不符（V4）",
						i+1, r+1, len(row), len(b.Headers))
				}
				total += len([]rune(strings.Join(row, "")))
			}
			total += len([]rune(b.Caption))
		case BlockCallout:
			if strings.TrimSpace(b.Text) == "" {
				return fmt.Errorf("doc: 第 %d 块说明缺少文本", i+1)
			}
			switch b.Tone {
			case ToneInfo, ToneWarning, ToneMissing:
			default:
				return fmt.Errorf("doc: 第 %d 块说明 tone=%q 非法", i+1, b.Tone)
			}
			total += len([]rune(b.Text))
		default:
			return fmt.Errorf("doc: 第 %d 块类型 %q 非法", i+1, b.Type)
		}
		if d.Structured && total-before > maxTotalChars {
			return fmt.Errorf("doc: 第 %d 个正文块超过 %d 字符，需按内容拆分", i+1, maxTotalChars)
		}
	}

	if !hasContent {
		return fmt.Errorf("doc: 至少要有一个段落或表格（V1）")
	}
	limit := maxTotalChars
	if d.Structured {
		limit = 10 * maxTotalChars
	}
	if total > limit {
		return fmt.Errorf("doc: 正文共 %d 字符，超过 %d 上限（V5），请拆分报告", total, limit)
	}

	for _, ind := range d.Indicators {
		switch ind.Status {
		case StatusValued:
			if ind.Value == nil {
				return fmt.Errorf("doc: 指标 %s 标记为 valued 但没有值（V7）", ind.Key)
			}
		case StatusMissing, StatusPartial:
			if strings.TrimSpace(ind.Note) == "" {
				return fmt.Errorf("doc: 指标 %s 未取到值，必须说明原因", ind.Key)
			}
		default:
			return fmt.Errorf("doc: 指标 %s 的状态 %q 非法", ind.Key, ind.Status)
		}
	}
	return nil
}

// hasManualOrdinal 检查文本是否以「一、」这类手写序号开头。
func hasManualOrdinal(text string) bool {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) < 2 {
		return false
	}
	return strings.ContainsRune("一二三四五六七八九十", runes[0]) && runes[1] == '、'
}
