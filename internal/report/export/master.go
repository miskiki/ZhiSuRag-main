package export

import (
	"fmt"
	"regexp"

	wordrender "github.com/Tencent/WeKnora/internal/report/render/docx"
)

var (
	masterParagraph = regexp.MustCompile(`(?s)<w:pPr>.*?</w:pPr>`)
	masterRun       = regexp.MustCompile(`(?s)<w:rPr>(.*?)</w:rPr>`)
	masterNumbering = regexp.MustCompile(`(?s)<w:numPr>.*?</w:numPr>`)
	masterBold      = regexp.MustCompile(`<w:b(?: [^>]*)?/>`)
	masterItalic    = regexp.MustCompile(`<w:i(?: [^>]*)?/>`)
	masterStrike    = regexp.MustCompile(`<w:strike(?: [^>]*)?/>`)
	masterFont      = regexp.MustCompile(`<w:rFonts(?: [^>]*)?/>`)
	masterColor     = regexp.MustCompile(`<w:color(?: [^>]*)?/>`)
)

func renderMasterDOCX(d document, dir, id string) ([]byte, error) {
	master := map[string]string{"monitoring": "monitoring", "employment": "periodic", "bottom_line": "thematic"}[id]
	return wordrender.RenderReferencePackage(dir, master, d.Title, "", func(roles map[string]string) (string, []string) {
		w := docxWriter{layout: d.layout, linkPrefix: "rIdReportLink"}
		w.masterParagraph(roles["title"], []run{{Text: d.Title}})

		// Markdown commonly uses H1 for the title, with sections starting at H2.
		firstLevel := 2
		for _, b := range d.Blocks {
			if b.Kind == "heading" && b.Level == 1 {
				firstLevel = 1
				break
			}
		}
		for _, b := range d.Blocks {
			switch {
			case b.Kind == "table":
				w.table(b)
			case b.Kind == "heading":
				level := min(b.Level-firstLevel+1, 3)
				w.masterParagraph(roles[fmt.Sprintf("heading%d", level)], b.Runs)
			case b.Kind == "paragraph" && !b.Quote && b.Indent == 0:
				w.masterParagraph(roles["paragraph"], b.Runs)
			default:
				w.paragraph(b)
			}
		}
		return w.body.String(), w.links
	})
}

func (w *docxWriter) masterParagraph(role string, runs []run) {
	pPr := masterParagraph.FindString(role)
	// The saved Markdown owns its heading labels, including any numbering.
	pPr = masterNumbering.ReplaceAllString(pPr, `<w:numPr><w:numId w:val="0"/></w:numPr>`)
	runXML := masterParagraph.ReplaceAllString(role, "")
	match := masterRun.FindStringSubmatch(runXML)
	var base string
	if len(match) > 0 {
		base = match[1]
	}
	w.body.WriteString("<w:p>")
	w.body.WriteString(pPr)
	for _, r := range runs {
		props := base
		if r.Bold {
			props = masterBold.ReplaceAllString(props, "")
		}
		if r.Italic {
			props = masterItalic.ReplaceAllString(props, "")
		}
		if r.Strike {
			props = masterStrike.ReplaceAllString(props, "")
		}
		if r.Code {
			props = masterFont.ReplaceAllString(props, `<w:rFonts w:ascii="Consolas" w:hAnsi="Consolas" w:eastAsia="Consolas"/>`)
		}
		if r.Link != "" {
			props = masterColor.ReplaceAllString(props, "")
		}
		w.writeStyledRun(r, props)
	}
	w.body.WriteString("</w:p>")
}
