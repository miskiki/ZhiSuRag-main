package plan

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Tencent/WeKnora/internal/report/llm"
	"github.com/Tencent/WeKnora/internal/report/template"
)

// TestLiveRefine 用真实模型跑一次语义匹配，用于评估实际效果。
// 默认跳过——它依赖本机模型服务，不应进入常规 CI。
//
//	REPORT_LLM_LIVE=1 go test ./internal/report/plan/ -run TestLiveRefine -v
func TestLiveRefine(t *testing.T) {
	if os.Getenv("REPORT_LLM_LIVE") == "" {
		t.Skip("设置 REPORT_LLM_LIVE=1 才执行真实模型调用")
	}

	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	tpls, err := template.Load(filepath.Join(root, "config", "report_templates"))
	if err != nil {
		t.Fatal(err)
	}
	anchors, err := template.LoadAnchors(filepath.Join(root, "config", "report_anchors.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	tables := sampleTables()
	before := Build(tpls["monitoring"], anchors, tables)
	beforeSQL := len(before.ByMethod(MethodSQL))
	t.Logf("规则匹配：%d 个字段可取数（共 %d）", beforeSQL, len(before.Fields))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	start := time.Now()
	after, err := Refine(ctx, before, tables, llm.New())
	if err != nil {
		t.Fatalf("语义匹配失败: %v", err)
	}
	elapsed := time.Since(start)

	sqlFields := after.ByMethod(MethodSQL)
	t.Logf("语义匹配后：%d 个字段可取数，耗时 %s", len(sqlFields), elapsed.Round(time.Second))

	shown := 0
	for _, f := range sqlFields {
		if f.Method != MethodSQL || shown >= 15 {
			continue
		}
		t.Logf("  %-24s → %s", f.Key, f.Column)
		shown++
	}

	if len(sqlFields) <= beforeSQL {
		t.Errorf("语义匹配没有带来任何新增映射（%d → %d）", beforeSQL, len(sqlFields))
	}
}
