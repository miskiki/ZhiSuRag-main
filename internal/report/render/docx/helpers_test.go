package docx

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"
)

// zipFiles 打开生成的 docx 包，供各用例按部件断言。
func zipFiles(t *testing.T, data []byte) []*zip.File {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("docx 不是合法 zip: %v", err)
	}
	return zr.File
}

// readZipEntry 读取部件内容。zip.File 本身不是 io.Reader，必须先 Open。
func readZipEntry(t *testing.T, f *zip.File) string {
	t.Helper()
	rc, err := f.Open()
	if err != nil {
		t.Fatalf("打开 %s 失败: %v", f.Name, err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("读取 %s 失败: %v", f.Name, err)
	}
	return string(b)
}
