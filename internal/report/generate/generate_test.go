package generate

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/report/fetch"
	"github.com/Tencent/WeKnora/internal/report/plan"
	"github.com/Tencent/WeKnora/internal/report/source/tabular"
	"github.com/Tencent/WeKnora/internal/report/template"
)

const testCSV = "市县,截至目前脱贫户数,截至目前脱贫人数,自然增加人数,自然减少人数\n" +
	"海口市,98765,251600,350,120\n"

// fakeWriter 区分两类调用：语义匹配返回空映射，成文返回固定正文。
type fakeWriter struct {
	textCalls int
}

func (f *fakeWriter) Complete(_ context.Context, _, user string) (string, error) {
	if strings.Contains(user, "## 待映射指标") {
		return `{"results":[]}`, nil
	}
	f.textCalls++
	return "本期脱贫人口 98765 户、251600 人，自然增加 350 人、自然减少 120 人，人口规模总体稳定。", nil
}

func setupGenerator(t *testing.T) (*Generator, *fakeWriter, func(*testing.T) (*template.Template, *template.AnchorSet)) {
	t.Helper()
	ctx := context.Background()

	dir := t.TempDir()
	csvPath := filepath.Join(dir, "a.csv")
	if err := os.WriteFile(csvPath, []byte(testCSV), 0o644); err != nil {
		t.Fatal(err)
	}
	store, err := tabular.NewStore(filepath.Join(dir, "db"), tabular.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	ref := tabular.Ref{TenantID: 1, KnowledgeID: "d1"}
	if _, err := store.Ensure(ctx, ref, tabular.Source{
		Path: csvPath, FileType: "csv", SHA256: "sha", DisplayName: "a.csv",
	}); err != nil {
		t.Fatal(err)
	}

	tables := []plan.Table{{
		Table: "k_d1", Sheet: "脱贫户和监测对象情况",
		Columns: []plan.Column{
			{Name: "市县", Kind: "text"},
			{Name: "截至目前脱贫户数", Kind: "integer"},
			{Name: "截至目前脱贫人数", Kind: "integer"},
			{Name: "自然增加人数", Kind: "integer"},
			{Name: "自然减少人数", Kind: "integer"},
		},
	}}

	w := &fakeWriter{}
	g := New(fetch.New(tabular.NewCollector(store), ref), tables, w)

	load := func(t *testing.T) (*template.Template, *template.AnchorSet) {
		root, _ := filepath.Abs(filepath.Join("..", "..", ".."))
		tpls, err := template.Load(filepath.Join(root, "config", "report_templates"))
		if err != nil {
			t.Fatal(err)
		}
		anchors, err := template.LoadAnchors(filepath.Join(root, "config", "report_anchors.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		return tpls["monitoring"], anchors
	}
	return g, w, load
}

func TestRunProducesDocument(t *testing.T) {
	g, w, load := setupGenerator(t)
	tpl, anchors := load(t)

	res, err := g.Run(context.Background(), tpl, anchors, Options{
		Title:       "防止返贫致贫监测对象情况分析报告",
		Period:      "（2026 年第 31 期）",
		Publisher:   "县乡村振兴局",
		SourceFiles: []string{"材料一.xlsx"},
	})
	if err != nil {
		t.Fatalf("生成失败: %v", err)
	}

	if res.Generated == 0 {
		t.Error("应至少生成一节正文")
	}
	if res.Skipped == 0 {
		t.Error("样例材料只有 4 列，必然有整节跳过")
	}
	if w.textCalls != res.Generated {
		t.Errorf("成文调用次数 %d 与实际生成章节数 %d 不一致", w.textCalls, res.Generated)
	}
	if err := res.Document.Validate(); err != nil {
		t.Errorf("产出文档不合法: %v", err)
	}

	// 有数据的章节应产生正文段落
	var hasBody bool
	for _, b := range res.Document.Blocks {
		if b.Type != "paragraph" {
			continue
		}
		for _, sp := range b.Spans {
			if strings.Contains(sp.Text, "98765") {
				hasBody = true
			}
		}
	}
	if !hasBody {
		t.Error("生成结果中未找到含取数值的正文")
	}
	t.Logf("生成 %d 节，跳过 %d 节，共 %d 块，核验问题 %d 条",
		res.Generated, res.Skipped, len(res.Document.Blocks), len(res.Problems))
}

// 模型写了数据里没有的数字时，核验必须删掉。
func TestRunVerifiesNumbers(t *testing.T) {
	g, _, load := setupGenerator(t)
	// 换成一个会编造数字的模型
	g.llm = &lyingWriter{}
	tpl, anchors := load(t)

	res, err := g.Run(context.Background(), tpl, anchors, Options{
		Title:       "防止返贫致贫监测对象情况分析报告",
		SourceFiles: []string{"材料一.xlsx"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range res.Document.Blocks {
		if b.Type != "paragraph" {
			continue
		}
		for _, sp := range b.Spans {
			if strings.Contains(sp.Text, "99999") {
				t.Error("编造的数字 99999 未被核验删除")
			}
		}
	}
}

type lyingWriter struct{}

func (lyingWriter) Complete(_ context.Context, _, user string) (string, error) {
	if strings.Contains(user, "## 待映射指标") {
		return `{"results":[]}`, nil
	}
	return "本期脱贫人口 99999 户，规模稳定。", nil
}

// 模型调用失败必须向上报错，不能产出半份报告。
func TestRunFailsOnLLMError(t *testing.T) {
	g, _, load := setupGenerator(t)
	g.llm = &errorWriter{}
	tpl, anchors := load(t)

	if _, err := g.Run(context.Background(), tpl, anchors, Options{
		Title:       "测试报告",
		SourceFiles: []string{"a.xlsx"},
	}); err == nil {
		t.Fatal("模型失败时应返回错误")
	}
}

type errorWriter struct{}

func (errorWriter) Complete(context.Context, string, string) (string, error) {
	return "", context.DeadlineExceeded
}

// 标题含手写序号时必须被 Validate 拦下。
func TestRunRejectsBadTitle(t *testing.T) {
	g, _, load := setupGenerator(t)
	tpl, anchors := load(t)

	_, err := g.Run(context.Background(), tpl, anchors, Options{
		Title:       "一、防止返贫致贫监测对象情况分析报告",
		SourceFiles: []string{"a.xlsx"},
	})
	if err == nil {
		t.Fatal("标题含手写序号应被拒绝")
	}
}
