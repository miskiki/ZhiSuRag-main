// Package reporttemplates supplies the same checked-in report templates to
// instruction-only skills and the existing analysis pipeline.
package reporttemplates

import (
	"embed"
	"fmt"
)

//go:embed monitoring.yaml employment.yaml bottom_line.yaml
var templates embed.FS

func Read(id string) (string, error) {
	switch id {
	case "monitoring", "employment", "bottom_line":
	default:
		return "", fmt.Errorf("unknown report template: %s", id)
	}
	b, err := templates.ReadFile(id + ".yaml")
	return string(b), err
}
