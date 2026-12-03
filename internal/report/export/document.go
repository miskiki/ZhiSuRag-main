// Package export renders saved, user-editable Markdown without imposing the
// evidence and indicator contracts of machine-generated analytical documents.
package export

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	pdfrender "github.com/Tencent/WeKnora/internal/report/render/pdf"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

type run struct {
	Text                       string
	Bold, Italic, Strike, Code bool
	Link                       string
	face                       string
	red                        bool
}

type block struct {
	Kind          string
	Level, Indent int
	Quote         bool
	Runs          []run
	Rows          [][][]run
}

type document struct {
	Title  string
	Blocks []block
	layout layout
}

// Render creates a real DOCX or PDF from a report's authoritative saved body.
// Unsupported media is rejected explicitly rather than silently omitted.
func Render(title, markdown, format string) ([]byte, error) {
	return RenderTemplate(title, markdown, format, "")
}

// RenderTemplate applies the layout associated with the saved report type.
func RenderTemplate(title, markdown, format, templateID string) ([]byte, error) {
	return RenderWithMasters(context.Background(), title, markdown, format, templateID, "", "")
}

// RenderWithMasters uses the configured Word masters for formal reports and
// converts the same Word layout to PDF when a converter is configured.
func RenderWithMasters(ctx context.Context, title, markdown, format, templateID, referenceDir, converter string) ([]byte, error) {
	if format != "docx" && format != "pdf" {
		return nil, fmt.Errorf("不支持的导出格式：%s", format)
	}
	doc, err := parse(title, markdown)
	if err != nil {
		return nil, err
	}
	doc.layout = reportLayout(templateID)
	if referenceDir != "" && doc.layout.formal && (format == "docx" || converter != "") {
		word, err := renderMasterDOCX(doc, referenceDir, templateID)
		if err != nil || format == "docx" {
			return word, err
		}
		ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
		defer cancel()
		return pdfrender.ConvertDOCX(ctx, converter, "", word)
	}
	if format == "docx" {
		return renderDOCX(doc)
	}
	return renderPDF(doc)
}

var mathSyntax = regexp.MustCompile(`(?s)\$\$.+?\$\$|\$[^\s$][^$\n]*\$|\\\(.+?\\\)|\\\[.+?\\\]`)
var internalCitation = regexp.MustCompile(`(?i)^<ref\s+id\s*=\s*"[cw][0-9]+"\s*/>$`)

// legacySourceTag 匹配聊天侧已展开的引用展示形态：<kb doc="…" chunk_id="…" kb_id="…" />
// 与 <web url="…" />。它们只是来源角标的渲染载体（前端 chatMarkdownRenderer 会渲染成角标），
// 导出时应当和 <ref/> 一样按内部引用忽略，而不是被判定为非法 HTML——否则任何带引用角标的
// 报告都无法导出 Word/PDF。
var legacySourceTag = regexp.MustCompile(`(?is)^<(?:kb|web)\b[^>]*?/>$`)

func parse(title, markdown string) (document, error) {
	d := document{Title: strings.TrimSpace(title)}
	if d.Title == "" || utf8.RuneCountInString(d.Title) > 300 {
		return d, fmt.Errorf("报告标题不能为空且不得超过 300 字符")
	}
	if strings.TrimSpace(markdown) == "" || utf8.RuneCountInString(markdown) > 100000 {
		return d, fmt.Errorf("报告正文不能为空且不得超过 100000 字符")
	}
	source := []byte(markdown)
	parser := goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.TaskList))
	root := parser.Parser().Parse(text.NewReader(source))
	var err error
	d.Blocks, err = parseBlocks(root, source, 0, false)
	if err != nil {
		return d, err
	}
	// The report title has its own field. Do not print it twice when the model
	// also included the conventional opening H1 in body_markdown.
	if len(d.Blocks) > 0 && d.Blocks[0].Kind == "heading" && strings.TrimSpace(plain(d.Blocks[0].Runs)) == d.Title {
		d.Blocks = d.Blocks[1:]
	}
	return d, nil
}

func parseBlocks(parent ast.Node, source []byte, indent int, quote bool) ([]block, error) {
	var blocks []block
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		b := block{Indent: indent, Quote: quote}
		switch v := n.(type) {
		case *ast.Heading:
			b.Kind, b.Level = "heading", v.Level
		case *ast.Paragraph, *ast.TextBlock:
			b.Kind = "paragraph"
		case *ast.Blockquote:
			children, err := parseBlocks(n, source, indent, true)
			if err != nil {
				return nil, err
			}
			blocks = append(blocks, children...)
			continue
		case *ast.List:
			i := v.Start
			for item := n.FirstChild(); item != nil; item = item.NextSibling() {
				children, err := parseBlocks(item, source, indent+1, quote)
				if err != nil {
					return nil, err
				}
				// Default Chinese PDF fonts may omit the Unicode bullet glyph.
				prefix := "- "
				if v.IsOrdered() {
					prefix = fmt.Sprintf("%d. ", i)
					i++
				}
				if len(children) > 0 {
					children[0].Runs = append([]run{{Text: prefix}}, children[0].Runs...)
				}
				blocks = append(blocks, children...)
			}
			continue
		case *ast.FencedCodeBlock:
			if strings.EqualFold(strings.TrimSpace(string(v.Language(source))), "mermaid") {
				return nil, fmt.Errorf("报告包含 Mermaid 图示，当前导出尚不支持，请先转换为正文或表格")
			}
			b.Kind = "code"
			b.Runs = []run{{Text: string(v.Lines().Value(source)), Code: true}}
		case *ast.CodeBlock:
			b.Kind = "code"
			b.Runs = []run{{Text: string(v.Lines().Value(source)), Code: true}}
		case *ast.ThematicBreak:
			b.Kind = "rule"
		case *ast.HTMLBlock:
			raw := bytes.TrimSpace(v.Lines().Value(source))
			if (internalCitation.Match(raw) || legacySourceTag.Match(raw)) && !v.HasClosure() {
				continue
			}
			return nil, fmt.Errorf("报告包含 HTML，当前导出尚不支持，请改为 Markdown 正文")
		case *extast.Table:
			b.Kind = "table"
			for row := n.FirstChild(); row != nil; row = row.NextSibling() {
				var cells [][]run
				for cell := row.FirstChild(); cell != nil; cell = cell.NextSibling() {
					runs, err := inline(cell, source, run{})
					if err != nil {
						return nil, err
					}
					cells = append(cells, runs)
				}
				b.Rows = append(b.Rows, cells)
			}
			if len(v.Alignments) > 30 {
				return nil, fmt.Errorf("报告表格超过 30 列，请拆分后导出")
			}
		default:
			return nil, fmt.Errorf("报告包含暂不支持的结构：%s", n.Kind())
		}
		if b.Kind == "heading" || b.Kind == "paragraph" {
			runs, err := inline(n, source, run{})
			if err != nil {
				return nil, err
			}
			b.Runs = runs
		}
		blocks = append(blocks, b)
	}
	return blocks, nil
}

func inline(parent ast.Node, source []byte, style run) ([]run, error) {
	var result []run
	for n := parent.FirstChild(); n != nil; n = n.NextSibling() {
		r := style
		switch v := n.(type) {
		case *ast.Text:
			raw := v.Segment.Value(source)
			if !r.Code && mathSyntax.MatchString(strings.ReplaceAll(string(raw), `\$`, "")) {
				return nil, fmt.Errorf("报告包含数学公式，当前导出尚不支持，请先转换为普通文字")
			}
			r.Text = string(raw)
			if !v.IsRaw() {
				r.Text = html.UnescapeString(string(util.UnescapePunctuations(raw)))
			}
			if v.HardLineBreak() {
				r.Text += "\n"
			} else if v.SoftLineBreak() {
				r.Text += " "
			}
		case *ast.String:
			r.Text = string(v.Value)
		case *ast.CodeSpan:
			r.Code = true
			var text strings.Builder
			for child := n.FirstChild(); child != nil; child = child.NextSibling() {
				text.Write(child.Text(source))
			}
			r.Text = text.String()
		case *ast.Emphasis:
			if v.Level == 2 {
				r.Bold = true
			} else {
				r.Italic = true
			}
			children, err := inline(n, source, r)
			if err != nil {
				return nil, err
			}
			result = append(result, children...)
			continue
		case *extast.Strikethrough:
			r.Strike = true
			children, err := inline(n, source, r)
			if err != nil {
				return nil, err
			}
			result = append(result, children...)
			continue
		case *ast.Link:
			r.Link = safeLink(string(v.Destination))
			children, err := inline(n, source, r)
			if err != nil {
				return nil, err
			}
			result = append(result, children...)
			continue
		case *ast.AutoLink:
			r.Text, r.Link = string(v.Label(source)), safeLink(string(v.URL(source)))
		case *extast.TaskCheckBox:
			r.Text = "[ ] "
			if v.IsChecked {
				r.Text = "[x] "
			}
		case *ast.Image:
			return nil, fmt.Errorf("报告包含图片，当前导出尚不支持，请移除图片或改为文字说明")
		case *ast.RawHTML:
			if internalCitation.Match(v.Segments.Value(source)) || legacySourceTag.Match(v.Segments.Value(source)) {
				continue
			}
			return nil, fmt.Errorf("报告包含 HTML，当前导出尚不支持，请改为 Markdown 正文")
		default:
			return nil, fmt.Errorf("报告包含暂不支持的格式：%s", n.Kind())
		}
		if r.Text != "" {
			result = append(result, r)
		}
	}
	return result, nil
}

func safeLink(value string) string {
	value = html.UnescapeString(string(util.UnescapePunctuations([]byte(value))))
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "mailto") {
		return ""
	}
	return value
}

func plain(runs []run) string {
	var b strings.Builder
	for _, r := range runs {
		b.WriteString(r.Text)
	}
	return b.String()
}
