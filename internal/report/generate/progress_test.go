package generate

import (
	"context"
	"testing"
)

// 任务队列要按阶段显示进度，Run 必须把阶段变化报出来。
// 这里锁死两件事：阶段顺序，以及成文阶段的计数递增。
func TestRunReportsProgress(t *testing.T) {
	g, _, load := setupGenerator(t)
	tpl, anchors := load(t)

	type event struct {
		stage string
		done  int
		total int
	}
	var events []event

	res, err := g.Run(context.Background(), tpl, anchors, Options{
		Title:       "测试报告",
		SourceFiles: []string{"材料.csv"},
		OnProgress: func(stage string, done, total int) {
			events = append(events, event{stage, done, total})
		},
	})
	if err != nil {
		t.Fatalf("生成失败: %v", err)
	}
	if len(events) == 0 {
		t.Fatal("应至少上报一次进度")
	}

	// 阶段必须按链路顺序出现，不允许回退
	order := map[string]int{
		StagePlanning: 0, StageFetching: 1, StageGenerating: 2, StageVerifying: 3,
	}
	last := -1
	for _, e := range events {
		idx, ok := order[e.stage]
		if !ok {
			t.Fatalf("未知阶段 %q", e.stage)
		}
		if idx < last {
			t.Fatalf("阶段回退：%q 出现在更晚阶段之后，完整序列 %v", e.stage, events)
		}
		last = idx
	}
	if events[0].stage != StagePlanning {
		t.Errorf("首个阶段应为 planning，实际 %q", events[0].stage)
	}
	if last != order[StageVerifying] {
		t.Errorf("最后一个阶段应为 verifying，实际 %q", events[len(events)-1].stage)
	}

	// 成文阶段逐节上报，done 应递增到与总节数一致
	var genDone, genTotal int
	sec := 0
	for _, e := range events {
		if e.stage != StageGenerating {
			continue
		}
		sec++
		if e.done <= genDone && genDone > 0 {
			t.Errorf("成文阶段 done 未递增: %d → %d", genDone, e.done)
		}
		genDone, genTotal = e.done, e.total
	}
	if sec == 0 {
		t.Fatal("成文阶段没有上报进度")
	}
	if genTotal != len(tpl.Sections) {
		t.Errorf("成文总数 = %d，应为模板章节数 %d", genTotal, len(tpl.Sections))
	}
	if genDone != genTotal {
		t.Errorf("成文收尾 done = %d，应等于 total %d", genDone, genTotal)
	}
	if res.Generated+res.Skipped != genTotal {
		t.Errorf("成文 %d + 跳过 %d 应等于总节数 %d", res.Generated, res.Skipped, genTotal)
	}
}

// OnProgress 是可选字段，不传时不能因为空指针 panic——现有调用方都没传。
func TestRunWithoutProgressCallback(t *testing.T) {
	g, _, load := setupGenerator(t)
	tpl, anchors := load(t)

	if _, err := g.Run(context.Background(), tpl, anchors, Options{Title: "无回调", SourceFiles: []string{"材料.csv"}}); err != nil {
		t.Fatalf("未设置回调时不应失败: %v", err)
	}
}
