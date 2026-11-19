// Package body provides conservative compatibility for historical report replies.
package body

import (
	"regexp"
	"strings"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

var closing = regexp.MustCompile(`^(如需进一步|如果您需要|如果你需要|希望这份|您可以继续|你可以继续|If you (need|would like))`)
var boldReportTitle = regexp.MustCompile(`^ {0,3}(?:\*\*[^*\n]+\*\*|__[^_\n]+__)\s*$`)

// ExtractLegacy never strips conversational text from ordinary answers or uses
// headings found inside code blocks. Structured new replies bypass this entirely.
func ExtractLegacy(query, answer string) *types.ReportSnapshot {
	if !IsReportRequest(query) {
		return nil
	}
	source := []byte(strings.ReplaceAll(answer, "\r\n", "\n"))
	root := goldmark.New().Parser().Parse(text.NewReader(source))
	for n := root.FirstChild(); n != nil; n = n.NextSibling() {
		if n.NextSibling() == nil || n.Lines().Len() == 0 {
			continue
		}
		var title string
		switch n.Kind() {
		case ast.KindHeading:
			title = strings.TrimSpace(string(n.Text(source)))
		case ast.KindParagraph:
			line := n.Lines().At(0)
			if n.Lines().Len() != 1 || !boldReportTitle.Match(line.Value(source)) {
				continue
			}
			raw := strings.TrimSpace(string(line.Value(source)))
			title = strings.TrimSpace(raw[2 : len(raw)-2])
		default:
			continue
		}
		if !strings.Contains(title, "报告") && !strings.Contains(strings.ToLower(title), "report") {
			continue
		}
		if strings.HasSuffix(title, "？") || strings.HasSuffix(title, "?") {
			continue
		}
		start := strings.LastIndex(string(source[:n.Lines().At(0).Start]), "\n") + 1
		end := len(source)
		last := root.LastChild()
		for last != n {
			p, ok := last.(*ast.Paragraph)
			if !ok || !closing.Match(p.Text(source)) || p.Lines().Len() == 0 {
				break
			}
			end = p.Lines().At(0).Start
			last = last.PreviousSibling()
		}
		if last == n {
			return nil
		}
		markdown := string(source[start:end])
		if n.Kind() == ast.KindParagraph {
			markdown = "# " + markdown
		}
		snapshot, _ := types.NewReportSnapshot(title, markdown, "")
		return snapshot
	}
	return nil
}
