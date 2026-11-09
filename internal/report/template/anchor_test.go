package template

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func repoAnchors(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "..", "..", "config", "report_anchors.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("锚点文件不存在: %v", err)
	}
	return p
}

func loadRealAnchors(t *testing.T) *AnchorSet {
	t.Helper()
	set, err := LoadAnchors(repoAnchors(t))
	if err != nil {
		t.Fatalf("加载锚点失败: %v", err)
	}
	return set
}

// 真实锚点文件必须能加载，且覆盖三份模板引用的全部锚点。
func TestLoadRealAnchors(t *testing.T) {
	set := loadRealAnchors(t)

	tpls, err := Load(repoTemplates(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := set.ValidateTemplates(tpls); err != nil {
		t.Fatalf("模板引用的锚点未全部定义: %v", err)
	}

	if got := len(set.Anchors); got < 25 {
		t.Errorf("锚点数量 %d，少于模板所需的 25 个", got)
	}
	for _, name := range []string{
		"overview_bundle", "elimination_bundle", "risks_total",
		"poverty_population_bundle", "labor_employment_bundle", "yulu_bundle",
	} {
		if _, ok := set.Anchors[name]; !ok {
			t.Errorf("缺少锚点 %q", name)
		}
	}
}

// 字段组必须正确合并：分类组展开为 类别 × 字段。
func TestResolveGroup(t *testing.T) {
	set := loadRealAnchors(t)

	r, ok := set.Resolve("risks_total")
	if !ok {
		t.Fatal("risks_total 未定义")
	}
	if len(r.Categories) != 11 {
		t.Errorf("11 类风险应有 11 个类别，实际 %d", len(r.Categories))
	}
	if len(r.PerCategory) != 3 {
		t.Errorf("每类应有 3 个字段（户数/人数/户占比），实际 %d", len(r.PerCategory))
	}
	if got := r.FieldCount(); got != 33 {
		t.Errorf("FieldCount = %d, want 33", got)
	}

	// 自带字段应叠加在组字段之上
	m, ok := set.Resolve("measures_total_all")
	if !ok {
		t.Fatal("measures_total_all 未定义")
	}
	if len(m.Categories) != 14 {
		t.Errorf("14 类措施应有 14 个类别，实际 %d", len(m.Categories))
	}
	if len(m.Fields) != 3 {
		t.Errorf("应叠加 3 个汇总字段，实际 %d", len(m.Fields))
	}
}

// 民政比对组被 5 个锚点复用，字段完全一致——这是「同一套口径只定义一次」的保证。
func TestSharedGroupConsistency(t *testing.T) {
	set := loadRealAnchors(t)

	names := []string{
		"poverty_population_bundle", "monitor_objects_bundle",
		"deduplicated_bundle", "new_identified_bundle", "uneliminated_bundle",
	}
	var first int
	for i, n := range names {
		r, ok := set.Resolve(n)
		if !ok {
			t.Fatalf("%s 未定义", n)
		}
		if i == 0 {
			first = len(r.Fields)
			continue
		}
		if len(r.Fields) != first {
			t.Errorf("%s 的字段数 %d 与 poverty_population_bundle 的 %d 不一致", n, len(r.Fields), first)
		}
	}
}

func TestAnchorValidateRejects(t *testing.T) {
	cases := map[string]string{
		"缺 version": `anchors:
  a: {label: x, fields: [{key: k, unit: 户}]}`,
		"无锚点": `version: "1"
anchors: {}`,
		"缺 label": `version: "1"
anchors:
  a: {fields: [{key: k, unit: 户}]}`,
		"缺字段": `version: "1"
anchors:
  a: {label: x}`,
		"引用不存在的组": `version: "1"
anchors:
  a: {label: x, group: 不存在}`,
		"字段缺单位": `version: "1"
anchors:
  a: {label: x, fields: [{key: k}]}`,
		"字段重名": `version: "1"
anchors:
  a: {label: x, fields: [{key: k, unit: 户}, {key: k, unit: 人}]}`,
		"组同时有 fields 和 categories": `version: "1"
groups:
  g: {label: x, fields: [{key: k, unit: 户}], categories: [a], per_category: [{key: n, unit: 户}]}
anchors:
  a: {label: x, group: g}`,
		"categories 缺 per_category": `version: "1"
groups:
  g: {label: x, categories: [a, b]}
anchors:
  a: {label: x, group: g}`,
	}

	for name, yamlText := range cases {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "a.yaml")
			if err := os.WriteFile(p, []byte(yamlText), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := LoadAnchors(p); err == nil {
				t.Error("应拒绝非法定义，实际通过")
			}
		})
	}
}

// 模板引用了未定义的锚点时必须报错——拼写错误在运行时只表现为「数据没注入」。
func TestValidateTemplatesCatchesTypo(t *testing.T) {
	set := loadRealAnchors(t)
	tpls := map[string]*Template{
		"demo": {
			ID: "demo",
			Sections: []Section{
				{ID: "s1", Anchors: []string{"elimination_bundel"}}, // 故意拼错
			},
		},
	}
	err := set.ValidateTemplates(tpls)
	if err == nil {
		t.Fatal("拼错的锚点名必须被拦住")
	}
	if !strings.Contains(err.Error(), "elimination_bundel") {
		t.Errorf("错误信息应指出具体锚点名，实际: %v", err)
	}
}

// 占比类字段必须带口径后缀（户/人）。真实材料上模型把 33.7%（人占比）
// 说成「占监测对象总户数」，根因就是字段名只写「占比」——它只能猜。
func TestPercentageFieldsCarryScope(t *testing.T) {
	set := loadRealAnchors(t)
	for name := range set.Anchors {
		r, ok := set.Resolve(name)
		if !ok {
			continue
		}
		for _, f := range r.Fields {
			// 只看以「占比/比例」结尾的字段：「未消除占比最高村」是村名，
			// 「剔除兜底未消除占比大于等于2percent村数」是村数，都不是占比值本身
			if !strings.HasSuffix(f.Key, "占比") && !strings.HasSuffix(f.Key, "比例") {
				continue
			}
			if !strings.Contains(f.Key, "户") && !strings.Contains(f.Key, "人") {
				t.Errorf("锚点 %s 的字段 %q 是占比但没写口径（户/人）", name, f.Key)
			}
		}
		for _, f := range r.PerCategory {
			if strings.HasSuffix(f.Key, "占比") && !strings.Contains(f.Key, "户") && !strings.Contains(f.Key, "人") {
				t.Errorf("锚点 %s 的分类字段 %q 没写口径", name, f.Key)
			}
		}
	}
}
