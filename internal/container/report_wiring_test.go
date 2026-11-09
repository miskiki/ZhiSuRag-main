package container

import (
	"path/filepath"
	"testing"

	"github.com/Tencent/WeKnora/internal/config"
)

// 未开启时构造函数必须返回 nil 而不是报错：报告是可选能力，
// 没配也应该正常启动。
func TestInitReportServiceDisabled(t *testing.T) {
	cases := []*config.ReportConfig{
		nil,
		{Enable: false},
	}
	for _, rc := range cases {
		svc, err := initReportService(&config.Config{Report: rc})
		if err != nil {
			t.Fatalf("未开启时不应报错: %v", err)
		}
		if svc != nil {
			t.Error("未开启时应返回 nil 服务")
		}
	}
}

// 关闭时 handler 为 nil，路由层据此整组跳过。
func TestInitReportHandlerNilWhenServiceNil(t *testing.T) {
	if h := initReportHandler(nil, nil, nil); h != nil {
		t.Error("服务为 nil 时 handler 应为 nil")
	}
}

// 开启且配置正确时能真正构造出来——这条同时验证模板与锚点路径解析。
func TestInitReportServiceEnabled(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	svc, err := initReportService(&config.Config{Report: &config.ReportConfig{
		Enable:      true,
		WorkDir:     t.TempDir(),
		TemplateDir: filepath.Join(root, "config", "report_templates"),
		AnchorFile:  filepath.Join(root, "config", "report_anchors.yaml"),
	}})
	if err != nil {
		t.Fatalf("构造失败: %v", err)
	}
	if svc == nil {
		t.Fatal("开启时应返回服务实例")
	}
	t.Cleanup(func() { _ = svc.Close() })

	if got := svc.Templates(); len(got) == 0 {
		t.Error("应至少加载到一个模板")
	}
}
