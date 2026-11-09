package generate

import (
	"strconv"
	"strings"

	"github.com/Tencent/WeKnora/internal/report/doc"
)

func reportOpening(d doc.ReportDocument) doc.Block {
	var sentences []string
	if d.DataCutoff != "" {
		sentences = append(sentences, "统计截止时间为"+d.DataCutoff+"。")
	}
	sentences = append(sentences, "本报告依据本期所选材料，按"+reportScope(d.Metadata.TemplateID)+"分项分析。")
	return evidenceParagraph(strings.Join(sentences, ""), "")
}

func reportScope(id string) string {
	switch id {
	case "monitoring":
		return "脱贫人口规模、防返贫监测对象及帮扶进展"
	case "employment":
		return "就业帮扶覆盖、务工风险及相关专项情况"
	default:
		return "保障对象类别和民政救助比对口径"
	}
}

// proseFromEvidence runs after verification so only approved rows are rendered.
func proseFromEvidence(blocks []doc.Block, id string) []doc.Block {
	var result []doc.Block
	for _, b := range blocks {
		if b.Type != doc.BlockTable {
			result = append(result, b)
			continue
		}
		if len(b.RowEvidence) > 0 {
			result = append(result, scalarParagraphs(b, id)...)
			continue
		}
		label, firstColumn, found := strings.Cut(b.Headers[0], " · ")
		if !found {
			firstColumn = label
		}
		for i, row := range b.Rows {
			var facts []string
			for col, value := range row {
				header := b.Headers[col]
				if col == 0 {
					header = firstColumn
				}
				facts = append(facts, evidenceCell(header, value))
			}
			text := strings.Join(facts, "，") + "。"
			if i == 0 && found {
				text = label + "方面，" + text
			}
			result = append(result, evidenceParagraph(text, b.ClaimKey))
		}
	}
	return result
}

func scalarParagraphs(b doc.Block, id string) []doc.Block {
	var blocks []doc.Block
	group := ""
	var facts []string
	flush := func() {
		if len(facts) > 0 {
			blocks = append(blocks, evidenceParagraph(strings.Join(facts, "，")+"。", ""))
			facts = nil
		}
	}
	for _, row := range b.Rows {
		next := b.Headers[0]
		if id == "bottom_line" {
			next = reliefMetricGroup(next, row[0])
		}
		if next != group {
			flush()
			blocks = append(blocks, doc.Block{Type: doc.BlockHeading, Level: 2, Text: next})
			group = next
		}
		label := strings.ReplaceAll(row[0], "2percent", "2%")
		facts = append(facts, label+"为"+row[1]+row[2])
		if len(facts) == 4 {
			flush()
		}
	}
	flush()
	return blocks
}

func reliefMetricGroup(scope, field string) string {
	switch scope {
	case "全省民政救助总量与防贫对象去重规模", "建档立卡兜底保障", "民政新增农村低保与防贫对象的双向比对":
		return scope
	}
	switch {
	case strings.HasPrefix(field, "四类人员"):
		return "与民政四类人员比对"
	case strings.HasPrefix(field, "低保边缘"), strings.HasPrefix(field, "支出型困难"):
		return "与低保边缘及支出型困难家庭比对"
	case strings.Contains(field, "低保"), strings.Contains(field, "特困"):
		return "与低保及特困供养人员比对"
	case strings.Contains(field, "残疾"):
		return "与持证残疾人比对"
	default:
		return "比对对象底数"
	}
}

func evidenceCell(header, value string) string {
	if header == "市" || header == "县" || header == "村" {
		return value
	}
	if _, err := strconv.ParseFloat(value, 64); err == nil {
		switch {
		case header == "月份":
			return value + "月"
		case strings.Contains(header, "%"):
			return strings.ReplaceAll(header, "（%）", "") + "为" + value + "%"
		case strings.HasSuffix(header, "户数"):
			return header + "为" + value + "户"
		case strings.HasSuffix(header, "人数"):
			return header + "为" + value + "人"
		}
	}
	return header + "为" + value
}

func evidenceParagraph(text, claim string) doc.Block {
	return doc.Block{Type: doc.BlockParagraph, Spans: []doc.Span{{Text: text, EvidenceRef: claim}}}
}
