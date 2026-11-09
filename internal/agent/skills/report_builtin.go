package skills

import (
	"embed"
	"fmt"

	reporttemplates "github.com/Tencent/WeKnora/config/report_templates"
)

//go:embed reports/*/SKILL.md
var reportFiles embed.FS

var reportNames = []string{"report-monitoring", "report-employment", "report-bottom-line"}

// ReportTemplateID maps built-in report skills to their canonical templates.
func ReportTemplateID(name string) string {
	switch name {
	case "report-monitoring":
		return "monitoring"
	case "report-employment":
		return "employment"
	case "report-bottom-line":
		return "bottom_line"
	}
	return ""
}

func LoadBuiltinReportSkill(name string) (*Skill, error) {
	if ReportTemplateID(name) == "" {
		return nil, fmt.Errorf("not a built-in report skill: %s", name)
	}
	b, err := reportFiles.ReadFile("reports/" + name + "/SKILL.md")
	if err != nil {
		return nil, err
	}
	skill, err := ParseSkillFile(string(b))
	if err != nil {
		return nil, err
	}
	skill.BasePath = "builtin://" + name
	skill.FilePath = skill.BasePath + "/SKILL.md"
	return skill, nil
}

func BuiltinReportMetadata() []*SkillMetadata {
	out := make([]*SkillMetadata, 0, len(reportNames))
	for _, name := range reportNames {
		s, err := LoadBuiltinReportSkill(name)
		if err == nil {
			out = append(out, s.ToMetadata())
		}
	}
	return out
}

type reportSkillSource struct{}

func (reportSkillSource) DiscoverSkills() ([]*SkillMetadata, error) {
	return BuiltinReportMetadata(), nil
}
func (reportSkillSource) LoadSkillInstructions(name string) (*Skill, error) {
	return LoadBuiltinReportSkill(name)
}
func (reportSkillSource) LoadSkillFile(name, path string) (*SkillFile, error) {
	if ReportTemplateID(name) == "" {
		return nil, fmt.Errorf("unknown report skill: %s", name)
	}
	var content string
	switch path {
	case "SKILL.md":
		b, err := reportFiles.ReadFile("reports/" + name + "/SKILL.md")
		if err != nil {
			return nil, err
		}
		content = string(b)
	case "template.yaml":
		var err error
		content, err = reporttemplates.Read(ReportTemplateID(name))
		if err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unknown report skill resource: %s", path)
	}
	return &SkillFile{Name: path, Path: "builtin://" + name + "/" + path, Content: content}, nil
}
func (reportSkillSource) ListSkillFiles(name string) ([]string, error) {
	if ReportTemplateID(name) == "" {
		return nil, fmt.Errorf("unknown report skill")
	}
	return []string{"SKILL.md", "template.yaml"}, nil
}
func (reportSkillSource) GetSkillBasePath(name string) (string, error) {
	return "", fmt.Errorf("report skills contain instructions only; script execution is not supported")
}
