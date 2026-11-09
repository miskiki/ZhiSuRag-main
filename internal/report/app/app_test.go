package app

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeRunner 替换真实链路：真链路要模型与字体，单测里既跑不动也不好断言。
type fakeRunner struct {
	mu    sync.Mutex
	calls int
	run   func(ctx context.Context, job Job, dir string, progress func(string, int, int)) (Stats, []Artifact, error)
}

func (f *fakeRunner) Run(
	ctx context.Context, job Job, dir string, progress func(string, int, int),
) (Stats, []Artifact, error) {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	if f.run != nil {
		return f.run(ctx, job, dir, progress)
	}
	outDir := filepath.Join(dir, "out")
	if err := os.MkdirAll(outDir, 0o750); err != nil {
		return Stats{}, nil, err
	}
	if err := os.WriteFile(filepath.Join(outDir, "pdf"), []byte("PDFDATA"), 0o644); err != nil {
		return Stats{}, nil, err
	}
	progress("generating", 1, 1)
	return Stats{Tables: 2, Sections: 3}, []Artifact{
		{Format: "pdf", Name: "报告.pdf", Size: 7},
	}, nil
}

func (f *fakeRunner) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func repoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func newTestService(t *testing.T, cfg Config, r runner) *Service {
	t.Helper()
	if cfg.TemplateDir == "" {
		cfg.TemplateDir = filepath.Join(repoRoot(t), "config", "report_templates")
	}
	if cfg.AnchorFile == "" {
		cfg.AnchorFile = filepath.Join(repoRoot(t), "config", "report_anchors.yaml")
	}
	if cfg.WorkDir == "" {
		cfg.WorkDir = t.TempDir()
	}
	s, err := newService(cfg, r)
	if err != nil {
		t.Fatalf("构造服务失败: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func material(name, content string) Material {
	return Material{
		Name: name, Size: int64(len(content)),
		Open: func() (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader(content)), nil
		},
	}
}

func sampleRequest() Request {
	return Request{TemplateID: "monitoring", Title: "测试报告", Formats: []string{"pdf"}}
}

// waitFor 轮询到期望状态，超时则失败并带上最后状态。
func waitFor(t *testing.T, s *Service, tenant uint64, id string, want Status) View {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var last View
	for time.Now().Before(deadline) {
		v, err := s.Get(context.Background(), tenant, id)
		if err != nil {
			t.Fatalf("查询任务失败: %v", err)
		}
		last = v
		if v.Status == want {
			return v
		}
		if v.Status.Terminal() && v.Status != want {
			t.Fatalf("任务进入终态 %s（期望 %s），错误: %s", v.Status, want, v.Error)
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("等待状态 %s 超时，当前 %s / %s", want, last.Status, last.Message)
	return View{}
}

func TestSubmitCompletesAndServesArtifact(t *testing.T) {
	s := newTestService(t, Config{}, &fakeRunner{})

	ctx := context.Background()
	view, err := s.Submit(ctx, 7, sampleRequest(), []Material{material("材料.xlsx", "data")})
	if err != nil {
		t.Fatalf("提交失败: %v", err)
	}
	if !strings.HasPrefix(view.ID, "rep_") {
		t.Errorf("任务号格式异常: %q", view.ID)
	}
	if view.Status != StatusQueued {
		t.Errorf("提交后状态 = %s，应为 queued", view.Status)
	}

	done := waitFor(t, s, 7, view.ID, StatusSucceeded)
	if done.Progress != 100 {
		t.Errorf("完成后进度 = %d，应为 100", done.Progress)
	}
	if done.Stats.Tables != 2 || done.Stats.Sections != 3 {
		t.Errorf("统计未回填: %+v", done.Stats)
	}
	if len(done.Artifacts) != 1 || done.Artifacts[0].Format != "pdf" {
		t.Fatalf("产物列表异常: %+v", done.Artifacts)
	}

	rc, art, err := s.Open(ctx, 7, view.ID, "pdf")
	if err != nil {
		t.Fatalf("下载失败: %v", err)
	}
	defer func() { _ = rc.Close() }()
	body, _ := io.ReadAll(rc)
	if string(body) != "PDFDATA" {
		t.Errorf("产物内容 = %q", body)
	}
	if art.Name != "报告.pdf" {
		t.Errorf("文件名 = %q", art.Name)
	}

	// 没请求的格式要明确报错，不能返回空文件
	if _, _, err := s.Open(ctx, 7, view.ID, "docx"); !errors.Is(err, ErrNoArtifact) {
		t.Errorf("未请求的格式应返回 ErrNoArtifact，实际 %v", err)
	}
}

func TestTenantIsolation(t *testing.T) {
	s := newTestService(t, Config{}, &fakeRunner{})
	ctx := context.Background()

	view, err := s.Submit(ctx, 1, sampleRequest(), []Material{material("材料.xlsx", "data")})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, 1, view.ID, StatusSucceeded)

	if _, err := s.Get(ctx, 2, view.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("其他租户不应看到该任务，实际错误 %v", err)
	}
	if _, _, err := s.Open(ctx, 2, view.ID, "pdf"); !errors.Is(err, ErrNotFound) {
		t.Errorf("其他租户不应下载该产物，实际错误 %v", err)
	}
	if got := s.List(ctx, 2); len(got) != 0 {
		t.Errorf("其他租户的列表应为空，实际 %d 条", len(got))
	}
	if got := s.List(ctx, 1); len(got) != 1 {
		t.Errorf("本租户列表应有 1 条，实际 %d 条", len(got))
	}
}

func TestQueueFullRejected(t *testing.T) {
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	r := &fakeRunner{run: func(ctx context.Context, job Job, dir string, _ func(string, int, int)) (Stats, []Artifact, error) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		return Stats{}, nil, nil
	}}
	s := newTestService(t, Config{MaxQueue: 1, Concurrency: 1}, r)
	ctx := context.Background()

	first, err := s.Submit(ctx, 1, sampleRequest(), []Material{material("a.xlsx", "x")})
	if err != nil {
		t.Fatal(err)
	}
	<-started // 保证第一个已被执行协程取走，队列空出来了

	if _, err := s.Submit(ctx, 1, sampleRequest(), []Material{material("b.xlsx", "x")}); err != nil {
		t.Fatalf("第二个任务应能排队: %v", err)
	}
	if _, err := s.Submit(ctx, 1, sampleRequest(), []Material{material("c.xlsx", "x")}); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("队列满时应拒绝，实际 %v", err)
	}

	close(release)
	waitFor(t, s, 1, first.ID, StatusSucceeded)
}

func TestValidationRejectsBadRequests(t *testing.T) {
	s := newTestService(t, Config{MaxFiles: 2}, &fakeRunner{})
	ctx := context.Background()
	ok := []Material{material("a.xlsx", "x")}

	cases := []struct {
		name string
		req  Request
		mat  []Material
		want string
	}{
		{"缺模板", Request{Title: "t"}, ok, "缺少报告模板"},
		{"模板不存在", Request{TemplateID: "nope", Title: "t"}, ok, "不存在"},
		{"缺标题", Request{TemplateID: "monitoring"}, ok, "缺少报告标题"},
		{"格式不支持", Request{TemplateID: "monitoring", Title: "t", Formats: []string{"doc"}}, ok, "不支持的输出格式"},
		{"无材料", Request{TemplateID: "monitoring", Title: "t"}, nil, "至少提供一份材料"},
		{"材料过多", Request{TemplateID: "monitoring", Title: "t"},
			[]Material{material("a.xlsx", "x"), material("b.xlsx", "x"), material("c.xlsx", "x")}, "超过上限"},
		{"扩展名不支持", Request{TemplateID: "monitoring", Title: "t"},
			[]Material{material("a.txt", "x")}, "格式不支持"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := s.Submit(ctx, 1, c.req, c.mat)
			if err == nil {
				t.Fatal("应拒绝该请求")
			}
			var ve *ValidationError
			if !errors.As(err, &ve) {
				t.Fatalf("应为参数错误，实际 %T: %v", err, err)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("错误信息 %q 未包含 %q", err.Error(), c.want)
			}
		})
	}
}

// 上传方可以在文件名里塞路径分隔符，试图把材料写到任务目录之外。
func TestMaterialNameCannotEscape(t *testing.T) {
	s := newTestService(t, Config{}, &fakeRunner{})
	ctx := context.Background()

	view, err := s.Submit(ctx, 1, sampleRequest(), []Material{material("../../evil.xlsx", "data")})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, 1, view.ID, StatusSucceeded)

	s.mu.Lock()
	job := s.jobs[view.ID]
	files := append([]MaterialFile(nil), job.Files...)
	s.mu.Unlock()

	if len(files) != 1 {
		t.Fatalf("材料数量 = %d", len(files))
	}
	if files[0].Name != "evil.xlsx" {
		t.Errorf("文件名未清洗: %q", files[0].Name)
	}
	wantDir := s.jobDir(1, view.ID)
	abs, _ := filepath.Abs(files[0].Path)
	if !strings.HasPrefix(abs, wantDir) {
		t.Errorf("材料落到了任务目录外: %s（任务目录 %s）", abs, wantDir)
	}
}

func TestTimeoutMarksJobFailed(t *testing.T) {
	r := &fakeRunner{run: func(ctx context.Context, job Job, dir string, _ func(string, int, int)) (Stats, []Artifact, error) {
		<-ctx.Done()
		return Stats{}, nil, ctx.Err()
	}}
	s := newTestService(t, Config{JobTimeout: 80 * time.Millisecond}, r)

	view, err := s.Submit(context.Background(), 1, sampleRequest(), []Material{material("a.xlsx", "x")})
	if err != nil {
		t.Fatal(err)
	}
	done := waitFor(t, s, 1, view.ID, StatusFailed)
	if !strings.Contains(done.Error, "超时") {
		t.Errorf("超时应给出明确原因，实际 %q", done.Error)
	}
}

func TestCleanupRemovesExpiredJobs(t *testing.T) {
	s := newTestService(t, Config{RetainHours: 1}, &fakeRunner{})
	ctx := context.Background()

	keep, err := s.Submit(ctx, 1, sampleRequest(), []Material{material("keep.xlsx", "x")})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, 1, keep.ID, StatusSucceeded)

	old, err := s.Submit(ctx, 1, sampleRequest(), []Material{material("old.xlsx", "x")})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, 1, old.ID, StatusSucceeded)

	// 把其中一个的完成时间改到保留期之外
	s.mutate(old.ID, func(j *Job) { j.FinishedAt = time.Now().Add(-2 * time.Hour) })
	s.cleanup()

	if _, err := s.Get(ctx, 1, old.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("过期任务应被清理，实际错误 %v", err)
	}
	if _, err := s.Get(ctx, 1, keep.ID); err != nil {
		t.Errorf("未过期任务不应被清理: %v", err)
	}
}

// 服务重启后，上次正在跑的任务不可能继续，必须明确失败而不是永远显示"进行中"。
func TestRecoverMarksRunningAsInterrupted(t *testing.T) {
	work := t.TempDir()
	dir := filepath.Join(work, "1", "rep_stale")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	raw := `{"id":"rep_stale","tenant_id":1,"status":"running","stage":"generating",
		"progress":60,"request":{"template_id":"monitoring","title":"旧任务","formats":["pdf"]},
		"created_at":"2026-11-01T10:00:00Z"}`
	if err := os.WriteFile(filepath.Join(dir, "job.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}

	s := newTestService(t, Config{WorkDir: work}, &fakeRunner{})

	v, err := s.Get(context.Background(), 1, "rep_stale")
	if err != nil {
		t.Fatalf("恢复后应能查到历史任务: %v", err)
	}
	if v.Status != StatusFailed {
		t.Errorf("中断任务状态 = %s，应为 failed", v.Status)
	}
	if !strings.Contains(v.Error, "重启") {
		t.Errorf("应说明中断原因，实际 %q", v.Error)
	}
}

// 关闭时还在排队的任务不会被执行，必须标失败，否则前端永远转圈。
func TestCloseFailsPendingJobs(t *testing.T) {
	started := make(chan struct{}, 1)
	r := &fakeRunner{run: func(ctx context.Context, job Job, dir string, _ func(string, int, int)) (Stats, []Artifact, error) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-ctx.Done()
		return Stats{}, nil, ctx.Err()
	}}
	s, err := newService(Config{
		WorkDir:     t.TempDir(),
		TemplateDir: filepath.Join(repoRoot(t), "config", "report_templates"),
		AnchorFile:  filepath.Join(repoRoot(t), "config", "report_anchors.yaml"),
		MaxQueue:    4,
	}, r)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	first, err := s.Submit(ctx, 1, sampleRequest(), []Material{material("a.xlsx", "x")})
	if err != nil {
		t.Fatal(err)
	}
	<-started
	second, err := s.Submit(ctx, 1, sampleRequest(), []Material{material("b.xlsx", "x")})
	if err != nil {
		t.Fatal(err)
	}

	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	for _, id := range []string{first.ID, second.ID} {
		s.mu.Lock()
		j := s.jobs[id]
		status := j.Status
		s.mu.Unlock()
		if status != StatusFailed {
			t.Errorf("任务 %s 关闭后状态 = %s，应为 failed", id, status)
		}
	}
	if _, err := s.Submit(ctx, 1, sampleRequest(), []Material{material("c.xlsx", "x")}); !errors.Is(err, ErrClosed) {
		t.Errorf("关闭后提交应返回 ErrClosed，实际 %v", err)
	}
}

// 进度百分比只能随着阶段推进单调不减，否则前端进度条会倒退。
func TestStageProgressMonotonic(t *testing.T) {
	seq := []struct {
		stage string
		done  int
		total int
	}{
		{"queued", 0, 0}, {"parsing", 0, 0}, {"planning", 0, 0},
		{"fetching", 0, 0}, {"generating", 0, 3}, {"generating", 3, 3},
		{"verifying", 0, 0}, {"rendering", 0, 0}, {"succeeded", 0, 0},
	}
	last := -1
	for _, s := range seq {
		got := stageProgress(s.stage, s.done, s.total)
		if got < last {
			t.Errorf("%s 进度 %d 小于上一阶段 %d", s.stage, got, last)
		}
		if got < 0 || got > 100 {
			t.Errorf("%s 进度越界: %d", s.stage, got)
		}
		last = got
	}
	if stageProgress("generating", 3, 3) != 85 {
		t.Errorf("成文收尾进度应为 85，实际 %d", stageProgress("generating", 3, 3))
	}
}

func TestSafeFileName(t *testing.T) {
	cases := map[string]string{
		"2026年第31期周监测报告": "2026年第31期周监测报告",
		"   ":            "分析报告",
		"":               "分析报告",
	}
	for in, want := range cases {
		if got := safeFileName(in); got != want {
			t.Errorf("safeFileName(%q) = %q，期望 %q", in, got, want)
		}
	}
	// 分隔符全部替换后不应残留路径字符
	got := safeFileName(`a/b:c*d?e"f<g>h|i`)
	for _, bad := range []string{"/", "\\", ":", "*", "?", `"`, "<", ">", "|"} {
		if strings.Contains(got, bad) {
			t.Errorf("结果 %q 仍含非法字符 %q", got, bad)
		}
	}
}
