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

// ExtractLegacy never strips conversational text from ordinary answers or uses
// headings found inside code blocks. Structured new replies bypass this entirely.
func ExtractLegacy(query, answer string) *types.ReportSnapshot {
	if !IsReportRequest(query) {
		return nil
	}
	if !strings.Contains(query, "报告") && !strings.Contains(strings.ToLower(query), "report") {
		return nil
	}
	source := []byte(strings.ReplaceAll(answer, "\r\n", "\n"))
	root := goldmark.New().Parser().Parse(text.NewReader(source))
	var heading *ast.Heading
	for n := root.FirstChild(); n != nil; n = n.NextSibling() {
		h, ok := n.(*ast.Heading)
		if !ok {
			continue
		}
		title := string(h.Text(source))
		if strings.Contains(title, "报告") || strings.Contains(strings.ToLower(title), "report") {
			heading = h
			break
		}
	}
	if heading == nil || heading.NextSibling() == nil || heading.Lines().Len() == 0 {
		return nil
	}
	start := heading.Lines().At(0).Start
	start = strings.LastIndex(string(source[:start]), "\n") + 1
	end := len(source)
	for n := root.LastChild(); n != nil && n != heading; n = n.PreviousSibling() {
		p, ok := n.(*ast.Paragraph)
		if !ok || !closing.Match(p.Text(source)) {
			break
		}
		if p.Lines().Len() > 0 {
			end = p.Lines().At(0).Start
		}
	}
	snapshot, err := types.NewReportSnapshot(string(heading.Text(source)), string(source[start:end]), "")
	if err != nil {
		return nil
	}
	return snapshot
}
