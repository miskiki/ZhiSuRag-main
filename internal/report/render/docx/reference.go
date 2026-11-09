package docx

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Tencent/WeKnora/internal/report/doc"
	"github.com/Tencent/WeKnora/internal/report/render"
)

type referenceSpec struct {
	File   string         `json:"file"`
	SHA256 string         `json:"sha256"`
	Roles  map[string]int `json:"roles"`
}

// RenderReference fills the reference package's paragraph roles in place and
// retains its section, header, footer layout, styles and embedded font parts.
func RenderReference(d doc.ReportDocument, dir, id string) ([]byte, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	return RenderReferencePackage(dir, id, d.Title, d.Metadata.Period, func(roles map[string]string) (string, []string) {
		return referenceBody(d, roles), nil
	})
}

// RenderReferencePackage fills a trusted Word master while retaining its layout parts.
// The callback returns the new body and any additional hyperlink relationships.
func RenderReferencePackage(dir, id, title, period string, fill func(map[string]string) (string, []string)) ([]byte, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return nil, err
	}
	var manifest struct {
		Templates map[string]referenceSpec `json:"templates"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return nil, err
	}
	spec, ok := manifest.Templates[id]
	if !ok || spec.File != id+".docx" || filepath.Base(spec.File) != spec.File {
		return nil, fmt.Errorf("Word 母版未登记")
	}
	raw, err = os.ReadFile(filepath.Join(dir, spec.File))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != spec.SHA256 {
		return nil, fmt.Errorf("Word 母版校验失败")
	}
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, err
	}
	f, err := z.Open("word/document.xml")
	if err != nil {
		return nil, err
	}
	body, err := io.ReadAll(io.LimitReader(f, 4<<20))
	f.Close()
	if err != nil {
		return nil, err
	}
	prefix, suffix, roles, err := referenceParts(body, spec)
	if err != nil {
		return nil, err
	}
	content, links := fill(roles)
	var out bytes.Buffer
	writer := zip.NewWriter(&out)
	for _, file := range z.File {
		switch file.Name {
		case "word/document.xml":
			err = writeReferencePart(writer, file.Name, prefix+content+suffix)
		case "docProps/core.xml":
			err = writeReferencePart(writer, file.Name, coreXML(doc.ReportDocument{Title: title, Metadata: doc.Metadata{Period: period}}))
		case "word/_rels/document.xml.rels":
			err = writeReferenceLinks(writer, file, links)
		case "word/footer1.xml":
			err = writeReferenceFooter(writer, file)
		default:
			err = writer.Copy(file)
		}
		if err != nil {
			_ = writer.Close()
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

var footerContentControl = regexp.MustCompile(`(?s)<w:sdt>.*?<w:sdtContent>(.*?)</w:sdtContent></w:sdt>`)
var footerPageField = regexp.MustCompile(`<w:instrText(?: [^>]*)?>\s*PAGE\b`)

func writeReferenceFooter(z *zip.Writer, file *zip.File) error {
	f, err := file.Open()
	if err != nil {
		return err
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	// LibreOffice renders page field instructions as text inside these WPS
	// content controls. Keep the original paragraph, runs and page fields.
	footer := footerContentControl.ReplaceAllFunc(raw, func(control []byte) []byte {
		content := footerContentControl.FindSubmatch(control)[1]
		if footerPageField.Match(content) {
			return content
		}
		return control
	})
	if bytes.Equal(raw, footer) {
		return z.Copy(file)
	}
	return writeReferencePart(z, file.Name, string(footer))
}

func writeReferenceLinks(z *zip.Writer, file *zip.File, links []string) error {
	if len(links) == 0 {
		return z.Copy(file)
	}
	f, err := file.Open()
	if err != nil {
		return err
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	start, end, ok := strings.Cut(string(raw), "</Relationships>")
	if !ok {
		return fmt.Errorf("Word 母版关系文件无效")
	}
	var rels strings.Builder
	rels.WriteString(start)
	for i, link := range links {
		id := fmt.Sprintf("rIdReportLink%d", i+1)
		fmt.Fprintf(&rels, `<Relationship Id="%s" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="%s" TargetMode="External"/>`, id, esc(link))
	}
	rels.WriteString("</Relationships>")
	rels.WriteString(end)
	return writeReferencePart(z, file.Name, rels.String())
}

func writeReferencePart(z *zip.Writer, name, value string) error {
	w, err := z.Create(name)
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, value)
	return err
}

func referenceParts(body []byte, spec referenceSpec) (string, string, map[string]string, error) {
	decoder := xml.NewDecoder(bytes.NewReader(body))
	var paragraphs []string
	var bodyStart, sectionStart int64
	depth := 0
	var start int64
	var name string
	for {
		offset := decoder.InputOffset()
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", "", nil, err
		}
		switch token := token.(type) {
		case xml.StartElement:
			if bodyStart == 0 {
				if token.Name.Local == "body" {
					bodyStart, depth = decoder.InputOffset(), 1
				}
				continue
			}
			if depth == 1 {
				start, name = offset, token.Name.Local
				if name == "sectPr" {
					sectionStart = start
				}
			}
			depth++
		case xml.EndElement:
			if bodyStart == 0 {
				continue
			}
			depth--
			if depth == 1 && name == "p" {
				paragraphs = append(paragraphs, string(body[start:decoder.InputOffset()]))
			}
		}
	}
	if bodyStart == 0 || sectionStart <= bodyStart {
		return "", "", nil, fmt.Errorf("Word 母版缺少正文或页面设置")
	}
	role := make(map[string]string)
	for _, key := range []string{"title", "publisher", "issue", "heading1", "heading2", "heading3", "paragraph"} {
		idx, ok := spec.Roles[key]
		if !ok || idx < 0 || idx >= len(paragraphs) || strings.Count(paragraphs[idx], "{{"+key+"}}") != 1 {
			return "", "", nil, fmt.Errorf("Word 母版角色 %s 无效", key)
		}
		role[key] = paragraphs[idx]
	}
	return string(body[:bodyStart]), string(body[sectionStart:]), role, nil
}

var referenceNumbering = regexp.MustCompile(`(?s)<w:numPr>.*?</w:numPr>`)

func referenceBody(d doc.ReportDocument, role map[string]string) string {
	var out strings.Builder
	appendRole := func(key, text string) {
		if text != "" {
			out.WriteString(strings.Replace(role[key], "{{"+key+"}}", esc(text), 1))
		}
	}
	appendRole("title", d.Title)
	appendRole("publisher", d.Metadata.Publisher)
	issue := d.Metadata.Period
	if issue == "" {
		issue = d.Metadata.Region
	}
	appendRole("issue", issue)
	var counts [4]int
	for _, block := range d.Blocks {
		switch block.Type {
		case doc.BlockHeading:
			level := block.Level
			counts[level]++
			for i := level + 1; i < len(counts); i++ {
				counts[i] = 0
			}
			key := fmt.Sprintf("heading%d", level)
			paragraph := referenceNumbering.ReplaceAllString(role[key], `<w:numPr><w:numId w:val="0"/></w:numPr>`)
			text := render.HeadingOrdinal(level, counts[level]) + block.Text
			out.WriteString(strings.Replace(paragraph, "{{"+key+"}}", esc(text), 1))
		case doc.BlockParagraph:
			var text strings.Builder
			text.WriteString(block.Lead)
			for _, span := range block.Spans {
				text.WriteString(span.Text)
			}
			appendRole("paragraph", text.String())
		case doc.BlockTable:
			out.WriteString(tableXML(block, render.DefaultStyle))
		case doc.BlockCallout:
			appendRole("paragraph", block.Text)
		}
	}
	return out.String()
}
