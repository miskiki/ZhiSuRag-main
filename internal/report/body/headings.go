package body

import (
	"regexp"
	"strings"

	"github.com/Tencent/WeKnora/internal/report/render"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

var headingOrdinal = regexp.MustCompile(`^(?:[一二三四五六七八九十百]+、|[0-9]+[、)）]|[0-9]+[.．]([^0-9]|$)|[（(](?:[一二三四五六七八九十百]+|[0-9]+)[）)])`)

// NumberTemplateHeadings puts the formal labels in the Markdown shared by
// chat, the editor and both exporters. Keep any labels already in the body.
func NumberTemplateHeadings(title, markdown string) string {
	source := []byte(markdown)
	root := goldmark.New().Parser().Parse(text.NewReader(source))
	headings := []*ast.Heading{}
	firstLevel := 6
	for n := root.FirstChild(); n != nil; n = n.NextSibling() {
		heading, ok := n.(*ast.Heading)
		if !ok || heading.Lines().Len() == 0 {
			continue
		}
		if len(headings) == 0 && strings.TrimSpace(string(heading.Text(source))) == title {
			continue
		}
		headings = append(headings, heading)
		firstLevel = min(firstLevel, heading.Level)
	}

	var result strings.Builder
	var counts [4]int
	cursor := 0
	for _, heading := range headings {
		level := heading.Level - firstLevel + 1
		if level >= len(counts) {
			continue
		}
		counts[level]++
		clear(counts[level+1:])
		if headingOrdinal.MatchString(strings.TrimSpace(string(heading.Text(source)))) {
			continue
		}
		start := heading.Lines().At(0).Start
		result.WriteString(markdown[cursor:start])
		result.WriteString(render.HeadingOrdinal(level, counts[level]))
		if level == 3 {
			result.WriteByte(' ')
		}
		cursor = start
	}
	if cursor == 0 && result.Len() == 0 {
		return markdown
	}
	result.WriteString(markdown[cursor:])
	return result.String()
}
