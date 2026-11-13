package body

import (
	"regexp"
	"strings"

	reporttemplates "github.com/Tencent/WeKnora/config/report_templates"
	"github.com/Tencent/WeKnora/internal/report/template"
	"github.com/Tencent/WeKnora/internal/types"
	"gopkg.in/yaml.v3"
)

var sectionYear = regexp.MustCompile(`^[0-9]{4}\s*`)

// ExtractCompletedTemplate recovers a full report returned as an ordinary
// answer after the template skill was authorized and loaded. Requiring the
// template's ordered outline avoids exporting summaries or clarifications.
func ExtractCompletedTemplate(id, answer string) *types.ReportSnapshot {
	if ContainsTable(answer) {
		return nil
	}
	raw, err := reporttemplates.Read(id)
	if err != nil {
		return nil
	}
	var spec template.Template
	if yaml.Unmarshal([]byte(raw), &spec) != nil || len(spec.Sections) == 0 {
		return nil
	}
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(answer, "\r\n", "\n")), "\n")
	title := strings.TrimSpace(strings.TrimLeft(lines[0], "#"))
	if (!strings.Contains(title, spec.Name) && (spec.DocumentTitle == "" || !strings.Contains(title, spec.DocumentTitle))) || strings.HasSuffix(title, "？") || strings.HasSuffix(title, "?") {
		return nil
	}
	lines[0] = "# " + title
	if normalizeTemplateOutline(lines, spec, false) != "" {
		return nil
	}
	for len(lines) > 1 {
		last := strings.TrimSpace(lines[len(lines)-1])
		if last != "" && !closing.MatchString(last) {
			break
		}
		lines = lines[:len(lines)-1]
	}
	markdown := NumberTemplateHeadings(title, strings.Join(lines, "\n"))
	snapshot, err := types.NewReportSnapshot(title, markdown, id)
	if err != nil {
		return nil
	}
	return snapshot
}

// NormalizeTemplateOutline recognizes the required sections and returns Markdown
// headings for the model's plain-text numbered sections as well.
func NormalizeTemplateOutline(id, markdown string) (normalized, missing string) {
	raw, err := reporttemplates.Read(id)
	if err != nil {
		return markdown, ""
	}
	var spec template.Template
	if yaml.Unmarshal([]byte(raw), &spec) != nil {
		return markdown, ""
	}
	lines := strings.Split("\n"+strings.ReplaceAll(markdown, "\r\n", "\n"), "\n")
	if missing := normalizeTemplateOutline(lines, spec, true); missing != "" {
		return markdown, missing
	}
	return strings.Join(lines[1:], "\n"), ""
}

func normalizeTemplateOutline(lines []string, spec template.Template, requireBody bool) string {
	section := 0
	hasBody := false
	for i, line := range lines[1:] {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
			if section < len(spec.Sections) {
				return spec.Sections[section].Title
			}
			break
		}
		heading := strings.TrimSpace(strings.TrimLeft(line, "#"))
		name := strings.TrimSpace(headingOrdinal.ReplaceAllString(heading, "$1"))
		isMarkdownHeading := line != heading
		if section == len(spec.Sections) {
			hasBody = hasBody || !isMarkdownHeading
			continue
		}
		if !isMarkdownHeading && name == heading {
			hasBody = true
			continue
		}
		expected := spec.Sections[section].Title
		if strings.HasPrefix(expected, "{{year}}") {
			expected = strings.TrimSpace(strings.TrimPrefix(expected, "{{year}}"))
			name = sectionYear.ReplaceAllString(name, "")
		}
		// Accept a duplicated word only when the corrected heading matches
		// the next section in the authorized template exactly.
		if name != expected && strings.ReplaceAll(name, "致贫致贫", "致贫") == expected {
			heading = strings.ReplaceAll(heading, "致贫致贫", "致贫")
			name = expected
			lines[i+1] = strings.ReplaceAll(lines[i+1], "致贫致贫", "致贫")
		}
		if name == expected {
			if requireBody && section > 0 && !hasBody {
				return spec.Sections[section-1].Title
			}
			hasBody = false
			if !isMarkdownHeading {
				lines[i+1] = "## " + heading
			}
			section++
		} else if !isMarkdownHeading {
			hasBody = true
		}
	}
	if section != len(spec.Sections) {
		return spec.Sections[section].Title
	}
	if requireBody && section > 0 && !hasBody {
		return spec.Sections[section-1].Title
	}
	return ""
}
