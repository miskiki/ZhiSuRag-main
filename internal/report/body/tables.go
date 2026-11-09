package body

import (
	"regexp"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	tableast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

var htmlTableTag = regexp.MustCompile(`(?i)<table(?:\s|>|/)`)

// ContainsTable detects Markdown and raw HTML tables in formal report bodies.
func ContainsTable(markdown string) bool {
	source := []byte(markdown)
	root := goldmark.New(goldmark.WithExtensions(extension.Table)).Parser().Parse(text.NewReader(source))
	var found bool
	_ = ast.Walk(root, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := node.(type) {
		case *tableast.Table:
			found = true
		case *ast.HTMLBlock:
			for i := 0; i < node.Lines().Len(); i++ {
				line := node.Lines().At(i)
				found = found || htmlTableTag.Match(line.Value(source))
			}
		case *ast.RawHTML:
			found = htmlTableTag.Match(node.Segments.Value(source))
		}
		if found {
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	return found
}
