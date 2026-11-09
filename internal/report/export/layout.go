package export

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/Tencent/WeKnora/internal/report/render"
)

type layout struct {
	render.Style
	formal            bool
	title, subheading paragraphStyle
}

type paragraphStyle struct {
	font                         string
	size, line, after, firstLine int // half-points for size, twips for distances
	red                          bool
}

// Values come from the title, heading and body roles in the reference DOCX
// files. Use the report title supplied by the author without inventing an
// issuing organization, masthead or issue number.
func reportLayout(id string) layout {
	l := layout{Style: render.DefaultStyle}
	switch id {
	case "monitoring":
		l.title = paragraphStyle{font: "黑体", size: 60, line: 800, red: true}
		l.subheading = paragraphStyle{font: "仿宋_GB2312", size: 32, line: 600, firstLine: 643}
	case "bottom_line", "employment":
		l.MarginTop, l.MarginRight, l.MarginBot, l.MarginLeft = 2098, 1474, 1984, 1587
		l.title = paragraphStyle{font: "方正小标宋简体", size: 44, line: 600, after: 330}
		l.subheading = paragraphStyle{font: "楷体_GB2312", size: 32, line: 600, firstLine: 642}
		if id == "employment" {
			l.title.font, l.title.after = "方正小标宋_GBK", 0
			l.subheading.firstLine = 643
		}
	default:
		return l
	}
	l.formal = true
	return l
}

func (l layout) paragraph(b block) paragraphStyle {
	p := paragraphStyle{font: l.BodyFont, size: l.BodySizeHalfPt, line: l.LineTwips, firstLine: l.FirstLineTwips()}
	switch b.Kind {
	case "title":
		return l.title
	case "heading":
		if b.Level > 2 {
			return l.subheading
		}
		p.font = l.HeadingFont
		if l.title.red {
			p.line, p.after, p.firstLine = 400, 160, 638
		}
	case "code":
		return paragraphStyle{font: "Consolas", size: 22, line: 340}
	}
	return p
}

var numericCell = regexp.MustCompile(`^[+-]?(?:[0-9]+|[0-9]{1,3}(?:,[0-9]{3})+)(?:\.[0-9]+)?[%％]?$`)

func cellAlignment(runs []run, header bool) string {
	text := strings.TrimSpace(plain(runs))
	switch {
	case header:
		return "center"
	case numericCell.MatchString(text):
		return "right"
	case utf8.RuneCountInString(text) <= 6:
		return "center"
	default:
		return "left"
	}
}
