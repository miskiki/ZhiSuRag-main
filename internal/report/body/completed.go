package body

import (
	"regexp"
	"strings"

	reporttemplates "github.com/Tencent/WeKnora/config/report_templates"
	"github.com/Tencent/WeKnora/internal/report/template"
	"github.com/Tencent/WeKnora/internal/types"
	"gopkg.in/yaml.v3"
)

var sectionPrefix = regexp.MustCompile(`^[一二三四五六七八九十]+、\s*`)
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
	snapshot, err := types.NewReportSnapshot(title, strings.Join(lines, "\n"), id)
	if err != nil {
		return nil
	}
	return snapshot
}

// FirstMissingTemplateSection reports where the ordered formal outline stops.
func FirstMissingTemplateSection(id, markdown string) string {
	raw, err := reporttemplates.Read(id)
	if err != nil {
		return ""
	}
	var spec template.Template
	if yaml.Unmarshal([]byte(raw), &spec) != nil {
		return ""
	}
	lines := strings.Split("\n"+strings.ReplaceAll(markdown, "\r\n", "\n"), "\n")
	return normalizeTemplateOutline(lines, spec, true)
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
		if line == heading && !sectionPrefix.MatchString(heading) {
			hasBody = true
			continue
		}
		if section == len(spec.Sections) {
			continue
		}
		name := sectionPrefix.ReplaceAllString(heading, "")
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
		}
		if name == expected {
			if requireBody && section > 0 && !hasBody {
				return spec.Sections[section-1].Title
			}
			hasBody = false
			lines[i+1] = "## " + heading
			section++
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
