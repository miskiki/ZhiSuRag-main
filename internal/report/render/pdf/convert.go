package pdf

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ConvertDOCX renders Word through an isolated LibreOffice profile.
func ConvertDOCX(ctx context.Context, executable, outDir string, word []byte) ([]byte, error) {
	dir, err := os.MkdirTemp(outDir, ".pdf-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	dir, err = filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "report.docx")
	if err := os.WriteFile(path, word, 0o600); err != nil {
		return nil, err
	}
	profilePath := filepath.ToSlash(filepath.Join(dir, "profile"))
	if !strings.HasPrefix(profilePath, "/") {
		profilePath = "/" + profilePath
	}
	profile := (&url.URL{Scheme: "file", Path: profilePath}).String()
	cmd := exec.CommandContext(ctx, executable, "-env:UserInstallation="+profile, "--headless", "--convert-to", "pdf:writer_pdf_Export", "--outdir", dir, path)
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("PDF 转换失败: %w", err)
	}
	return os.ReadFile(filepath.Join(dir, "report.pdf"))
}
