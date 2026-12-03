// Package render 定义报告的版式参数，供 docx 与 pdf 两个渲染器共用。
//
// 单一来源是「同源双渲染」的物理保证：改一处字号，两种格式同时生效，
// 不会出现 Word 与 PDF 版式不一致。
package render

import (
	"os"
	"strings"
)

// Style 是一份报告的全部版式参数。
//
// 参数集中在此，不散落在渲染函数里：一是让「改版式」变成改一组常量而不是
// 追着十几个字符串替换；二是为后续客户自定义版式留出入口。
//
// 取值依据见 docs/superpowers/specs/2026-11-03-docx-style-spec.md，
// 其中页面几何、正文字体字号、表格线宽来自参考模板实测，三处差异已逐条记录理由。
type Style struct {
	// BodyFont 是正文与表格正文字体。
	BodyFont string
	// HeadingFont 是一级标题与报头字体。
	HeadingFont string
	// BodySizeHalfPt 是正文字号，单位为半磅（16pt → 32）。
	BodySizeHalfPt int
	// LineTwips 是固定行距，单位为 twips（30pt → 600）。
	LineTwips int
	// TitleSizeHalfPt 是报告标题字号（30pt → 60）。
	TitleSizeHalfPt int
	// TableSizeHalfPt 是表格字号（10pt → 20）。
	TableSizeHalfPt int

	// 页面几何，单位 twips。
	PageWidth   int
	PageHeight  int
	MarginTop   int
	MarginRight int
	MarginBot   int
	MarginLeft  int
	HeaderDist  int
	FooterDist  int

	// 表格底色。
	HeaderFill  string
	EvenRowFill string
}

// DefaultStyle 是版式规范 v1 的取值。
//
// 字体名允许用环境变量覆盖：DOCX 只记录字体名，最终由打开文档的机器提供字形，
// 不同单位的公文字体约定不同（仿宋/楷体/小标宋），不重新编译即可切换。
var DefaultStyle = func() Style {
	s := Style{
		BodyFont:        "仿宋_GB2312",
		HeadingFont:     "黑体",
		BodySizeHalfPt:  32, // 三号 16pt
		LineTwips:       600,
		TitleSizeHalfPt: 60, // 30pt
		TableSizeHalfPt: 20,

	PageWidth:   11906,
	PageHeight:  16838,
	MarginTop:   1440,
	MarginRight: 1800,
	MarginBot:   1440,
	MarginLeft:  1800,
	HeaderDist:  851,
	FooterDist:  992,

	HeaderFill:  "F3F4F6",
	EvenRowFill: "FAFAFA",
	}
	if v := strings.TrimSpace(os.Getenv("REPORT_DOCX_BODY_FONT")); v != "" {
		s.BodyFont = v
	}
	if v := strings.TrimSpace(os.Getenv("REPORT_DOCX_HEADING_FONT")); v != "" {
		s.HeadingFont = v
	}
	return s
}()

// UsableWidth 是版心宽度（twips），表格不得超出。
func (s Style) UsableWidth() int {
	w := s.PageWidth - s.MarginLeft - s.MarginRight
	if w <= 0 {
		return s.PageWidth
	}
	return w
}

// FirstLineTwips 是两字符首行缩进的 twips 数。
//
// 一个汉字宽约等于字号，两字符即 2×字号。16pt 字号下为 640 twips，
// 与参考模板的 firstLine=640 一致。
func (s Style) FirstLineTwips() int {
	return s.BodySizeHalfPt * 20
}

// BodySizePt 返回正文字号（pt）。
func (s Style) BodySizePt() float64 { return float64(s.BodySizeHalfPt) / 2 }

// TitleSizePt 返回标题字号（pt）。
func (s Style) TitleSizePt() float64 { return float64(s.TitleSizeHalfPt) / 2 }

// TableSizePt 返回表格字号（pt）。
func (s Style) TableSizePt() float64 { return float64(s.TableSizeHalfPt) / 2 }

// LineHeightPt 返回固定行距（pt）。
func (s Style) LineHeightPt() float64 { return float64(s.LineTwips) / 20 }
