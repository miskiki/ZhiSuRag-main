package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Tencent/WeKnora/internal/report/doc"
)

// Each job owns its checkpoint directory. The exact prompt is hashed so
// a resumed job cannot reuse a chapter composed with different evidence.
func sectionCheckpoint(dir, sectionID, input string) string {
	sum := sha256.Sum256([]byte("section-v1\x00" + sectionID + "\x00" + input))
	return filepath.Join(dir, "sections", hex.EncodeToString(sum[:])+".json")
}

func loadSection(dir, id, input string) []doc.Block {
	data, err := os.ReadFile(sectionCheckpoint(dir, id, input))
	if err != nil {
		return nil
	}
	var blocks []doc.Block
	if json.Unmarshal(data, &blocks) != nil {
		return nil
	}
	return blocks
}

func saveSection(dir, id, input string, blocks []doc.Block) error {
	path := sectionCheckpoint(dir, id, input)
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	data, err := json.Marshal(blocks)
	if err != nil {
		return err
	}
	return writeAtomic(path, data)
}

func writeAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".report-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

type compiledReport struct {
	Document doc.ReportDocument `json:"document"`
	Stats    Stats              `json:"stats"`
}

func compiledPath(dir string, revision int) string {
	if revision <= 1 {
		return filepath.Join(dir, "report.json")
	}
	return filepath.Join(dir, fmt.Sprintf("report-r%d.json", revision))
}

func artifactDir(revision int) string {
	if revision <= 1 {
		return "out"
	}
	return fmt.Sprintf("out-r%d", revision)
}

func readCompiledReport(dir string, revision int) (compiledReport, error) {
	var out compiledReport
	data, err := os.ReadFile(compiledPath(dir, revision))
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(data, &out)
	return out, err
}

func saveCompiledReport(dir string, revision int, report compiledReport) error {
	data, err := json.Marshal(report)
	if err != nil {
		return err
	}
	return writeAtomic(compiledPath(dir, revision), data)
}

func readArtifactManifest(dir string) []Artifact {
	data, err := os.ReadFile(filepath.Join(dir, "artifacts.json"))
	if err != nil {
		return nil
	}
	var out []Artifact
	if json.Unmarshal(data, &out) != nil {
		return nil
	}
	return out
}
