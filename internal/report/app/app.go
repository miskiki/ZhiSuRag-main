// Package app 把报告链路编排成可提交、可查询、可下载的后台任务。
//
// 为什么不放在 handler 里：一次生成要解析材料、跑 SQL、调用模型逐节成文，
// 实测耗时在分钟级。HTTP 请求只负责收下任务并返回任务号，执行放到工作协程，
// 否则必然撞上网关超时。
//
// 任务状态落盘为 job.json，因此服务重启后已完成的产物仍可下载；正在执行的
// 任务会被标记为失败并给出原因——半成品报告比没有报告更危险。
package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Tencent/WeKnora/internal/report/template"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
)

// 默认值。配置项留空时生效。
const (
	defaultMaxMaterialMB = 64
	defaultMaxFiles      = 20
	defaultMaxQueue      = 10
	defaultConcurrency   = 1
	defaultRetainHours   = 24
	defaultJobTimeout    = 20 * time.Minute
	// maxListed 是列表接口返回的最大条数。任务多了以后翻页价值不大，
	// 用户真正要找的是最近几份。
	maxListed = 50
)

// 输出格式。
const (
	FormatPDF  = "pdf"
	FormatDocx = "docx"
)

// 可接受的原始材料扩展名。
var allowedExt = map[string]bool{".xlsx": true, ".xls": true, ".csv": true}

// 对外错误。handler 依赖这几个值决定 HTTP 状态码。
var (
	ErrNotFound   = errors.New("报告任务不存在")
	ErrQueueFull  = errors.New("报告任务排队已满，请稍后重试")
	ErrClosed     = errors.New("报告服务已关闭")
	ErrNoArtifact = errors.New("该任务没有请求的输出格式")
)

// ValidationError 表示请求本身不合法，调用方应回 400 而不是 500。
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func invalid(format string, args ...any) error {
	return &ValidationError{Msg: fmt.Sprintf(format, args...)}
}

// Config 是报告服务的运行参数。
type Config struct {
	// WorkDir 是任务工作目录。按租户与任务号分区。
	WorkDir string
	// TemplateDir 是模板目录，空则按仓库默认位置查找。
	TemplateDir string
	// AnchorFile 是锚点表路径，空则按仓库默认位置查找。
	AnchorFile   string
	ReferenceDir string
	PDFConverter string

	MaxMaterialMB int
	MaxFiles      int
	MaxQueue      int
	Concurrency   int
	RetainHours   int
	// JobTimeout 是单个任务的总时限，到点中断并标记失败。
	JobTimeout time.Duration

	LLMBaseURL string
	LLMModel   string
	// LLMTimeout 是单次模型调用的超时，不是整个任务的超时。
	LLMTimeout time.Duration

	FontBody string
	FontHead string
}

func (c *Config) normalize() {
	if strings.TrimSpace(c.WorkDir) == "" {
		c.WorkDir = filepath.Join(os.TempDir(), "zhishu-reports")
	}
	c.TemplateDir = resolvePath(c.TemplateDir, filepath.Join("config", "report_templates"))
	c.AnchorFile = resolvePath(c.AnchorFile, filepath.Join("config", "report_anchors.yaml"))
	if c.MaxMaterialMB <= 0 {
		c.MaxMaterialMB = defaultMaxMaterialMB
	}
	if c.MaxFiles <= 0 {
		c.MaxFiles = defaultMaxFiles
	}
	if c.MaxQueue <= 0 {
		c.MaxQueue = defaultMaxQueue
	}
	if c.Concurrency <= 0 {
		c.Concurrency = defaultConcurrency
	}
	if c.RetainHours <= 0 {
		c.RetainHours = defaultRetainHours
	}
	if c.JobTimeout <= 0 {
		c.JobTimeout = defaultJobTimeout
	}
}

// resolvePath 在配置为空时回退到默认相对路径，并在几个常见位置里挑真实存在的那个。
//
// 服务可能从仓库根目录启动，也可能从部署目录、以可执行文件所在目录为根启动。
// 写死相对路径会在其中一半场景下找不到文件，而报错信息里只显示"目录不存在"，
// 排查成本很高。
func resolvePath(configured, rel string) string {
	if strings.TrimSpace(configured) != "" {
		return configured
	}
	candidates := []string{rel}
	if exe, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(exe), rel))
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return rel
}

// Status 是任务状态。
type Status string

const (
	StatusQueued           Status = "queued"
	StatusRunning          Status = "running"
	StatusSucceeded        Status = "succeeded"
	StatusNeedsReview      Status = "needs_review"
	StatusExportIncomplete Status = "export_incomplete"
	StatusPaused           Status = "paused"
	StatusFailed           Status = "failed"
)

// Terminal 表示任务已结束，不会再变化。
func (s Status) Terminal() bool {
	return s == StatusSucceeded || s == StatusNeedsReview || s == StatusExportIncomplete || s == StatusPaused || s == StatusFailed
}

// Request 是提交报告时的业务参数。
type Request struct {
	TemplateID string   `json:"template_id"`
	Title      string   `json:"title"`
	Period     string   `json:"period,omitempty"`
	Region     string   `json:"region,omitempty"`
	Publisher  string   `json:"publisher,omitempty"`
	DataCutoff string   `json:"data_cutoff,omitempty"`
	Formats    []string `json:"formats"`
}

// MaterialFile 是一份已落到任务目录里的材料。
type MaterialFile struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Ext    string `json:"ext"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

// Stats 是一次生成的统计，用于前端展示"取到多少、缺多少"。
type Stats struct {
	Tables          int      `json:"tables"`
	FieldsSQL       int      `json:"fields_sql"`
	FieldsDerived   int      `json:"fields_derived"`
	FieldsMissing   int      `json:"fields_missing"`
	Sections        int      `json:"sections"`
	SectionsSkipped int      `json:"sections_skipped"`
	Problems        int      `json:"problems"`
	FieldsFailed    int      `json:"fields_failed"`
	SectionsPending int      `json:"sections_pending"`
	NeedsReview     bool     `json:"needs_review"`
	ExportsFailed   []string `json:"exports_failed,omitempty"`
}

// Artifact 是一份已生成的产物。
type Artifact struct {
	Format string `json:"format"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
}

// Job 是任务的完整内部状态，会逐次原子写入 job.json。
type Job struct {
	ID           string         `json:"id"`
	TenantID     uint64         `json:"tenant_id"`
	Status       Status         `json:"status"`
	Stage        string         `json:"stage"`
	Progress     int            `json:"progress"`
	StageDone    int            `json:"stage_done"`
	StageTotal   int            `json:"stage_total"`
	Message      string         `json:"message"`
	Request      Request        `json:"request"`
	SourceFiles  []string       `json:"source_files"`
	Files        []MaterialFile `json:"files"`
	Stats        Stats          `json:"stats"`
	Artifacts    []Artifact     `json:"artifacts"`
	Error        string         `json:"error,omitempty"`
	CreatedAt    time.Time      `json:"created_at"`
	StartedAt    time.Time      `json:"started_at,omitempty"`
	FinishedAt   time.Time      `json:"finished_at,omitempty"`
	OwnerUserID  string         `json:"owner_user_id,omitempty"`
	KnowledgeIDs []string       `json:"knowledge_ids,omitempty"`
	RetryExports bool           `json:"retry_exports,omitempty"`
	Revision     int            `json:"revision,omitempty"`
}

// View 是对外暴露的任务快照。
//
// 与 Job 分开：Job 里的 Files 带着服务器绝对路径，不该出现在 HTTP 响应里。
type View struct {
	ID          string     `json:"id"`
	Status      Status     `json:"status"`
	Stage       string     `json:"stage"`
	Progress    int        `json:"progress"`
	StageDone   int        `json:"stage_done"`
	StageTotal  int        `json:"stage_total"`
	Revision    int        `json:"revision"`
	Message     string     `json:"message"`
	Request     Request    `json:"request"`
	SourceFiles []string   `json:"source_files,omitempty"`
	Stats       Stats      `json:"stats"`
	Artifacts   []Artifact `json:"artifacts,omitempty"`
	Error       string     `json:"error,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	StartedAt   time.Time  `json:"started_at,omitempty"`
	FinishedAt  time.Time  `json:"finished_at,omitempty"`
}

func (j *Job) view() View {
	v := View{
		ID: j.ID, Status: j.Status, Stage: j.Stage, Progress: j.Progress,
		StageDone: j.StageDone, StageTotal: j.StageTotal,
		Revision: max(1, j.Revision),
		Message:  j.Message, Request: j.Request, SourceFiles: j.SourceFiles,
		Stats: j.Stats, Error: j.Error,
		CreatedAt: j.CreatedAt, StartedAt: j.StartedAt, FinishedAt: j.FinishedAt,
	}
	if len(j.Artifacts) > 0 {
		v.Artifacts = append([]Artifact(nil), j.Artifacts...)
	}
	if len(j.SourceFiles) > 0 {
		v.SourceFiles = append([]string(nil), j.SourceFiles...)
	}
	return v
}

// Material 是一份待解析材料的内容来源，由调用方构造。
//
// 用 Open 而不是路径：材料可能来自 multipart 上传，也可能来自知识库对象存储，
// 编排层不该知道两者的区别。
type Material struct {
	Name string
	// Size 为已知大小时用于提前拒绝，0 表示未知，由落盘时的上限兜住。
	Size int64
	Open func() (io.ReadCloser, error)
}

// runner 执行一次真实的报告生成。
//
// 抽成接口是为了让编排逻辑可测：真正的链路要模型、DuckDB 与字体，
// 单元测试用假实现替换，才能把状态机、并发、租户隔离单独验清楚。
type runner interface {
	Run(ctx context.Context, job Job, dir string, progress func(stage string, done, total int)) (Stats, []Artifact, error)
}

// task 是队列中的一项。
type task struct {
	jobID    string
	tenantID uint64
}

// Service 是报告任务服务。
type Service struct {
	cfg       Config
	templates map[string]*template.Template
	anchors   *template.AnchorSet
	runner    runner
	maxBytes  int64

	mu         sync.Mutex
	jobs       map[string]*Job
	cancels    map[string]context.CancelFunc
	chatSubmit sync.Mutex

	queue chan *task
	wg    sync.WaitGroup

	closed    chan struct{}
	closeOnce sync.Once

	// now 可在测试中替换，避免等真实时间。
	now func() time.Time
}

// New 构造报告服务。模板或锚点加载失败时返回错误——配置不对应该在启动时
// 暴露，而不是等到用户提交时才报"模板不存在"。
func New(cfg Config) (*Service, error) {
	return newService(cfg, nil)
}

func newService(cfg Config, r runner) (*Service, error) {
	cfg.normalize()

	tpls, err := template.Load(cfg.TemplateDir)
	if err != nil {
		return nil, fmt.Errorf("app: 加载报告模板失败（%s）: %w", cfg.TemplateDir, err)
	}
	anchors, err := template.LoadAnchors(cfg.AnchorFile)
	if err != nil {
		return nil, fmt.Errorf("app: 加载锚点表失败（%s）: %w", cfg.AnchorFile, err)
	}

	s := &Service{
		cfg:       cfg,
		templates: tpls,
		anchors:   anchors,
		maxBytes:  int64(cfg.MaxMaterialMB) << 20,
		jobs:      make(map[string]*Job),
		cancels:   make(map[string]context.CancelFunc),
		queue:     make(chan *task, cfg.MaxQueue),
		closed:    make(chan struct{}),
		now:       time.Now,
	}
	if r != nil {
		s.runner = r
	} else {
		s.runner = newPipelineRunner(tpls, anchors, cfg)
	}

	if err := os.MkdirAll(cfg.WorkDir, 0o750); err != nil {
		return nil, fmt.Errorf("app: 无法创建工作目录 %s: %w", cfg.WorkDir, err)
	}
	s.recover()
	s.cleanup()

	for i := 0; i < cfg.Concurrency; i++ {
		s.wg.Add(1)
		go s.worker()
	}
	s.wg.Add(1)
	go s.cleanupLoop()
	return s, nil
}

// Templates 返回可用模板 ID，供前端下拉。
func (s *Service) Templates() []string {
	out := make([]string, 0, len(s.templates))
	for id := range s.templates {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// Submit 收下任务并排队。
//
// 材料在这里就落盘，而不是等执行时再读：上传用的是 multipart 临时文件，
// 请求结束即被回收；知识库读流也不保证可重放。
func (s *Service) Submit(ctx context.Context, tenantID uint64, req Request, materials []Material) (View, error) {
	return s.submit(ctx, tenantID, newJobID(), "", nil, req, materials)
}

// SubmitChat binds one durable job to an already allocated assistant message.
func (s *Service) SubmitChat(ctx context.Context, tenantID uint64, messageID string, ids []string, req Request, materials []Material) (View, error) {
	parsed, err := uuid.Parse(messageID)
	owner, ok := types.UserIDFromContext(ctx)
	if err != nil || parsed.String() != messageID || !ok || owner == "" {
		return View{}, invalid("无法绑定报告任务与当前答复")
	}
	s.chatSubmit.Lock()
	defer s.chatSubmit.Unlock()
	s.mu.Lock()
	existing := s.jobs[messageID]
	if existing != nil {
		if !jobVisible(ctx, existing, tenantID) {
			s.mu.Unlock()
			return View{}, ErrNotFound
		}
		view := existing.view()
		s.mu.Unlock()
		return view, nil
	}
	s.mu.Unlock()
	return s.submit(ctx, tenantID, messageID, owner, ids, req, materials)
}

func (s *Service) submit(ctx context.Context, tenantID uint64, id, owner string, ids []string, req Request, materials []Material) (View, error) {
	req = normalizeRequest(req)
	if err := s.validate(req, materials); err != nil {
		return View{}, err
	}
	select {
	case <-s.closed:
		return View{}, ErrClosed
	default:
	}

	dir := s.jobDir(tenantID, id)
	inputDir := filepath.Join(dir, "input")
	if err := os.MkdirAll(inputDir, 0o750); err != nil {
		return View{}, fmt.Errorf("app: 创建任务目录失败: %w", err)
	}

	files, err := s.writeMaterials(ctx, inputDir, materials)
	if err != nil {
		_ = os.RemoveAll(dir)
		return View{}, err
	}

	names := make([]string, 0, len(files))
	for _, f := range files {
		names = append(names, f.Name)
	}

	job := &Job{
		ID: id, TenantID: tenantID,
		Status: StatusQueued, Stage: "queued", Progress: 0, Message: "排队中",
		Request: req, SourceFiles: names, Files: files,
		CreatedAt:   s.now(),
		OwnerUserID: owner, KnowledgeIDs: append([]string(nil), ids...),
	}

	// 先落盘再注册：注册之后执行协程可能立刻改它，这时再序列化就是并发读。
	queued := copyJob(job)
	if err := s.persist(&queued); err != nil {
		_ = os.RemoveAll(dir)
		return View{}, fmt.Errorf("保存报告任务失败: %w", err)
	}

	s.mu.Lock()
	s.jobs[id] = job
	s.mu.Unlock()

	select {
	case s.queue <- &task{jobID: id, tenantID: tenantID}:
	default:
		// 队列满：回滚，别留一个永远排不上的任务让用户空等。
		s.mu.Lock()
		delete(s.jobs, id)
		s.mu.Unlock()
		_ = os.RemoveAll(dir)
		return View{}, ErrQueueFull
	}
	// 返回落盘时的快照，而不是内存里那个对象：任务已入队，
	// 执行协程随时会改它，直接读会与并发写撞上。
	return queued.view(), nil
}

// List 返回指定租户最近的任务，按创建时间倒序。
func (s *Service) List(ctx context.Context, tenantID uint64) []View {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]View, 0, len(s.jobs))
	for _, j := range s.jobs {
		if !jobVisible(ctx, j, tenantID) {
			continue
		}
		out = append(out, j.view())
	}
	sort.Slice(out, func(i, k int) bool { return out[i].CreatedAt.After(out[k].CreatedAt) })
	if len(out) > maxListed {
		out = out[:maxListed]
	}
	return out
}

// Get 返回单个任务。不存在与不属于该租户都返回 ErrNotFound——
// 区分开会让调用方能探测别的租户有哪些任务号。
func (s *Service) Get(ctx context.Context, tenantID uint64, id string) (View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	j, ok := s.jobs[id]
	if !ok || !jobVisible(ctx, j, tenantID) {
		return View{}, ErrNotFound
	}
	return j.view(), nil
}

func jobVisible(ctx context.Context, job *Job, tenantID uint64) bool {
	owner, _ := types.UserIDFromContext(ctx)
	return job.TenantID == tenantID && (job.OwnerUserID == "" || owner == job.OwnerUserID)
}

func (s *Service) SourceIDs(ctx context.Context, tenantID uint64, id string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job, ok := s.jobs[id]
	if !ok || !jobVisible(ctx, job, tenantID) {
		return nil, ErrNotFound
	}
	return append([]string(nil), job.KnowledgeIDs...), nil
}

func (s *Service) Retry(ctx context.Context, tenantID uint64, id string) (View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil || !jobVisible(ctx, j, tenantID) || j.OwnerUserID == "" {
		return View{}, ErrNotFound
	}
	if _, running := s.cancels[id]; running || !j.Status.Terminal() || j.Status == StatusSucceeded {
		return View{}, invalid("该任务当前不可重试")
	}
	if len(s.queue) >= cap(s.queue) {
		return View{}, ErrQueueFull
	}
	select {
	case <-s.closed:
		return View{}, ErrClosed
	default:
	}
	next := copyJob(j)
	next.RetryExports = j.Revision > 1 || j.Status == StatusExportIncomplete || (j.Status == StatusFailed && len(j.Stats.ExportsFailed) != 0)
	next.Status, next.Stage, next.Message, next.Error = StatusQueued, "queued", "等待续跑", ""
	next.Artifacts = nil
	next.FinishedAt = time.Time{}
	if err := s.persist(&next); err != nil {
		return View{}, err
	}
	select {
	case s.queue <- &task{jobID: id, tenantID: tenantID}:
		*j = next
	default:
		if err := s.persist(j); err != nil {
			return View{}, err
		}
		return View{}, ErrQueueFull
	}
	return j.view(), nil
}

func (s *Service) Pause(ctx context.Context, tenantID uint64, id string) (View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil || !jobVisible(ctx, j, tenantID) || j.OwnerUserID == "" {
		return View{}, ErrNotFound
	}
	switch j.Status {
	case StatusQueued:
		j.Status, j.Stage, j.Message, j.FinishedAt = StatusPaused, "paused", "任务已暂停", s.now()
	case StatusRunning:
		if cancel := s.cancels[id]; cancel != nil {
			cancel()
			j.Message = "正在暂停，已完成章节保留"
		}
	default:
		return View{}, invalid("该任务当前不可暂停")
	}
	if err := s.persist(j); err != nil {
		return View{}, err
	}
	return j.view(), nil
}

// Open 打开一份产物。返回值包含文件名与长度，供 handler 设置响应头。
func (s *Service) Open(ctx context.Context, tenantID uint64, id, format string) (io.ReadCloser, Artifact, error) {
	return s.OpenRevision(ctx, tenantID, id, format, 0)
}

func (s *Service) OpenRevision(ctx context.Context, tenantID uint64, id, format string, requested int) (io.ReadCloser, Artifact, error) {
	s.mu.Lock()
	j, ok := s.jobs[id]
	if !ok || !jobVisible(ctx, j, tenantID) {
		s.mu.Unlock()
		return nil, Artifact{}, ErrNotFound
	}
	var found *Artifact
	revision := j.Revision
	artifacts := j.Artifacts
	if requested > max(1, revision) || requested < 0 {
		s.mu.Unlock()
		return nil, Artifact{}, ErrNotFound
	}
	if requested > 0 && requested != max(1, revision) {
		revision = requested
		artifacts = readArtifactManifest(filepath.Join(s.jobDir(tenantID, id), artifactDir(revision)))
	}
	for i := range artifacts {
		if artifacts[i].Format == format {
			a := artifacts[i]
			found = &a
			break
		}
	}
	s.mu.Unlock()

	if found == nil {
		return nil, Artifact{}, ErrNoArtifact
	}
	f, err := os.Open(filepath.Join(s.jobDir(tenantID, id), artifactDir(revision), found.Format))
	if err != nil {
		return nil, Artifact{}, fmt.Errorf("app: 打开产物失败: %w", err)
	}
	return f, *found, nil
}

// Close 停止接收新任务并结束在跑的任务。
func (s *Service) Close() error {
	s.closeOnce.Do(func() {
		close(s.closed)
		s.mu.Lock()
		for _, cancel := range s.cancels {
			cancel()
		}
		s.mu.Unlock()
	})
	s.wg.Wait()

	// 还在排队没被取走的任务不会再执行了，明确标成失败，
	// 否则前端会永远转圈。
	now := s.now()
	s.mu.Lock()
	var left []Job
	for _, j := range s.jobs {
		if !j.Status.Terminal() {
			j.Status = StatusFailed
			j.Stage = "closed"
			j.Message = "服务已停止"
			j.Error = "报告服务停止，任务未完成"
			j.FinishedAt = now
			left = append(left, copyJob(j))
		}
	}
	s.mu.Unlock()
	for i := range left {
		s.persist(&left[i])
	}
	return nil
}

// —— 内部实现 ——

func normalizeRequest(req Request) Request {
	req.TemplateID = strings.TrimSpace(req.TemplateID)
	req.Title = strings.TrimSpace(req.Title)
	req.Period = strings.TrimSpace(req.Period)
	req.Region = strings.TrimSpace(req.Region)
	req.Publisher = strings.TrimSpace(req.Publisher)
	req.DataCutoff = strings.TrimSpace(req.DataCutoff)

	if len(req.Formats) == 0 {
		req.Formats = []string{FormatPDF, FormatDocx}
	}
	seen := make(map[string]bool, len(req.Formats))
	out := make([]string, 0, len(req.Formats))
	for _, f := range req.Formats {
		f = strings.ToLower(strings.TrimSpace(f))
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	req.Formats = out
	return req
}

func (s *Service) validate(req Request, materials []Material) error {
	if req.TemplateID == "" {
		return invalid("缺少报告模板")
	}
	if _, ok := s.templates[req.TemplateID]; !ok {
		return invalid("报告模板 %q 不存在", req.TemplateID)
	}
	if req.Title == "" {
		return invalid("缺少报告标题")
	}
	if len(req.Formats) == 0 {
		return invalid("至少需要一种输出格式")
	}
	for _, f := range req.Formats {
		if f != FormatPDF && f != FormatDocx {
			return invalid("不支持的输出格式 %q，仅支持 pdf / docx", f)
		}
	}
	if len(materials) == 0 {
		return invalid("请至少提供一份材料")
	}
	if len(materials) > s.cfg.MaxFiles {
		return invalid("材料数量 %d 超过上限 %d", len(materials), s.cfg.MaxFiles)
	}
	var total int64
	for _, m := range materials {
		if m.Open == nil {
			return invalid("材料 %q 缺少内容", m.Name)
		}
		if m.Size > s.maxBytes {
			return invalid("材料 %q 超过单次提交上限 %d MB", m.Name, s.cfg.MaxMaterialMB)
		}
		total += m.Size
	}
	if total > s.maxBytes {
		return invalid("材料总大小超过上限 %d MB", s.cfg.MaxMaterialMB)
	}
	return nil
}

// writeMaterials 把材料逐份落到任务目录，返回落地信息。
func (s *Service) writeMaterials(ctx context.Context, dir string, materials []Material) ([]MaterialFile, error) {
	out := make([]MaterialFile, 0, len(materials))
	var total int64

	for i, m := range materials {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("app: 保存材料被中断: %w", err)
		}
		name, err := sanitizeName(m.Name)
		if err != nil {
			return nil, err
		}
		// 同名材料加上序号，避免后一份覆盖前一份——覆盖掉的那份不会报错，
		// 只会让报告少一整块数据。
		dst := filepath.Join(dir, fmt.Sprintf("%02d_%s", i+1, name))

		rc, err := m.Open()
		if err != nil {
			return nil, fmt.Errorf("app: 读取材料 %q 失败: %w", m.Name, err)
		}
		size, sum, err := copyLimited(dst, rc, s.maxBytes-total)
		_ = rc.Close()
		if err != nil {
			return nil, fmt.Errorf("app: 保存材料 %q 失败: %w", m.Name, err)
		}
		total += size

		out = append(out, MaterialFile{
			Name: name, Path: dst,
			Ext:    strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), "."),
			SHA256: sum, Size: size,
		})
	}
	return out, nil
}

// sanitizeName 清洗上传文件名。
//
// 只取 basename：上传方可以构造 "../.." 之类的内容试图写出任务目录。
func sanitizeName(raw string) (string, error) {
	base := filepath.Base(strings.ReplaceAll(raw, "\\", "/"))
	base = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, base)
	base = strings.TrimSpace(base)
	if base == "" || base == "." || base == ".." {
		return "", invalid("材料文件名为空或不合法")
	}
	if ext := strings.ToLower(filepath.Ext(base)); !allowedExt[ext] {
		return "", invalid("材料 %q 的格式不支持，仅支持 xlsx / xls / csv", base)
	}
	if runes := []rune(base); len(runes) > 120 {
		base = string(runes[:120-len([]rune(filepath.Ext(base)))]) + filepath.Ext(base)
	}
	return base, nil
}

// copyLimited 落盘并在超过上限时中断。
//
// 多读一个字节就能区分"正好等于上限"和"超过上限"，不会把超限文件静默截断。
func copyLimited(dst string, src io.Reader, limit int64) (int64, string, error) {
	if limit <= 0 {
		return 0, "", invalid("材料总大小超过上限")
	}
	f, err := os.Create(dst)
	if err != nil {
		return 0, "", err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(src, limit+1))
	closeErr := f.Close()
	if err != nil {
		return 0, "", err
	}
	if closeErr != nil {
		return 0, "", closeErr
	}
	if n > limit {
		return 0, "", invalid("材料总大小超过上限")
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

func newJobID() string {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand 失败极罕见；退回时间戳保证仍可生成唯一 ID。
		return "rep_" + strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return "rep_" + hex.EncodeToString(b[:])
}

func (s *Service) jobDir(tenantID uint64, jobID string) string {
	return filepath.Join(s.cfg.WorkDir, strconv.FormatUint(tenantID, 10), jobID)
}

// mutate 在持锁状态下修改任务，然后把快照落盘。
//
// 落盘放在锁外：写文件比改内存慢几个数量级，持锁写会把并发查询全部拖住。
func (s *Service) mutate(id string, fn func(*Job)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	if !ok {
		return
	}
	fn(j)
	_ = s.persist(j)
}

// copyJob 深拷贝任务。切片字段必须复制，否则快照与原件共用一个底层数组。
func copyJob(j *Job) Job {
	c := *j
	if j.Files != nil {
		c.Files = append([]MaterialFile(nil), j.Files...)
	}
	if j.Artifacts != nil {
		c.Artifacts = append([]Artifact(nil), j.Artifacts...)
	}
	if j.SourceFiles != nil {
		c.SourceFiles = append([]string(nil), j.SourceFiles...)
	}
	if j.Request.Formats != nil {
		c.Request.Formats = append([]string(nil), j.Request.Formats...)
	}
	return c
}

func (s *Service) persist(j *Job) error {
	dir := s.jobDir(j.TenantID, j.ID)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, "job.json"), raw)
}

// recover 加载磁盘上已有的任务。
//
// 正在执行的任务在重启后不可能继续，标记失败并说明原因；已完成的保留，
// 产物仍然可以下载。恢复失败不影响服务启动——历史任务的可见性不该阻断新请求。
func (s *Service) recover() {
	tenants, err := os.ReadDir(s.cfg.WorkDir)
	if err != nil {
		return
	}
	for _, t := range tenants {
		if !t.IsDir() {
			continue
		}
		jobsDir := filepath.Join(s.cfg.WorkDir, t.Name())
		entries, err := os.ReadDir(jobsDir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(jobsDir, e.Name(), "job.json"))
			if err != nil {
				continue
			}
			var j Job
			if err := json.Unmarshal(raw, &j); err != nil || j.ID == "" {
				continue
			}
			if !j.Status.Terminal() && j.OwnerUserID != "" {
				j.Status, j.Stage, j.Message = StatusPaused, "paused", "服务重启，重新核对材料权限后可从已完成章节续跑"
				j.FinishedAt = s.now()
				_ = s.persist(&j)
			} else if !j.Status.Terminal() {
				j.Status = StatusFailed
				j.Stage = "interrupted"
				j.Message = "服务重启，任务中断"
				j.Error = "生成过程中服务重启，任务未完成，请重新提交"
				j.FinishedAt = s.now()
				s.persist(&j)
			}
			s.mu.Lock()
			s.jobs[j.ID] = &j
			s.mu.Unlock()
		}
	}
}

// cleanupLoop 定期清理过期任务。
func (s *Service) cleanupLoop() {
	defer s.wg.Done()
	ticker := time.NewTicker(10 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-s.closed:
			return
		case <-ticker.C:
			s.cleanup()
		}
	}
}

// cleanup 删除超过保留期的任务目录。
//
// 只删已结束的任务：跑着的任务目录被删会让正在写产物的协程报一堆莫名错误。
func (s *Service) cleanup() {
	cutoff := s.now().Add(-time.Duration(s.cfg.RetainHours) * time.Hour)

	tenants, err := os.ReadDir(s.cfg.WorkDir)
	if err != nil {
		return
	}
	for _, t := range tenants {
		if !t.IsDir() {
			continue
		}
		jobsDir := filepath.Join(s.cfg.WorkDir, t.Name())
		entries, err := os.ReadDir(jobsDir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			dir := filepath.Join(jobsDir, e.Name())

			s.mu.Lock()
			j, known := s.jobs[e.Name()]
			running := known && !j.Status.Terminal()
			s.mu.Unlock()
			if running {
				continue
			}
			if known && j.FinishedAt.After(cutoff) {
				continue
			}
			if !known {
				// 不在内存里的目录多半是上次异常退出留下的，按修改时间判断
				info, err := e.Info()
				if err != nil || info.ModTime().After(cutoff) {
					continue
				}
			}

			if err := os.RemoveAll(dir); err != nil {
				continue
			}
			s.mu.Lock()
			delete(s.jobs, e.Name())
			s.mu.Unlock()
		}
	}
}

// worker 是执行协程。
func (s *Service) worker() {
	defer s.wg.Done()
	for {
		// 先看停止信号：select 在多个就绪分支间随机选择，队列里还有任务时
		// 光靠下面那个 select 会有一半概率继续取新任务，导致关停后卡住。
		select {
		case <-s.closed:
			return
		default:
		}
		select {
		case <-s.closed:
			return
		case t := <-s.queue:
			s.execute(t)
		}
	}
}

func (s *Service) execute(t *task) {
	// 已经被关停的队列项不会再执行，直接标失败——否则前端会一直转圈。
	select {
	case <-s.closed:
		s.mutate(t.jobID, func(j *Job) {
			j.Status = StatusFailed
			j.Stage = "closed"
			j.Message = "服务已停止"
			j.Error = "报告服务停止，任务未完成"
			j.FinishedAt = s.now()
		})
		return
	default:
	}

	ctx, cancel := context.WithTimeout(context.Background(), s.cfg.JobTimeout)
	defer cancel()

	s.mu.Lock()
	j, ok := s.jobs[t.jobID]
	if !ok || j.Status != StatusQueued {
		s.mu.Unlock()
		return
	}
	s.cancels[t.jobID] = cancel
	j.Status, j.Stage, j.Progress, j.Message, j.StartedAt = StatusRunning, "parsing", 3, "正在解析材料", s.now()
	snapshot := copyJob(j)
	_ = s.persist(&snapshot)
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.cancels, t.jobID)
		s.mu.Unlock()
	}()

	stats, artifacts, err := s.runner.Run(ctx, snapshot, s.jobDir(t.tenantID, t.jobID),
		func(stage string, done, total int) {
			s.mutate(t.jobID, func(j *Job) {
				j.Stage = stage
				j.StageDone, j.StageTotal = done, total
				j.Progress = stageProgress(stage, done, total)
				j.Message = stageMessage(stage, done, total)
			})
		})
	if snapshot.OwnerUserID != "" && errors.Is(ctx.Err(), context.Canceled) {
		s.mutate(t.jobID, func(j *Job) {
			j.Status, j.Stage, j.Message, j.FinishedAt = StatusPaused, "paused", "任务已暂停，已完成章节保留", s.now()
		})
		return
	}

	if err != nil {
		msg := err.Error()
		if errors.Is(err, context.DeadlineExceeded) {
			msg = fmt.Sprintf("生成超时（超过 %s），请减少材料或稍后重试", s.cfg.JobTimeout)
		}
		s.mutate(t.jobID, func(j *Job) {
			j.Status = StatusFailed
			j.Error = msg
			j.Message = "生成失败"
			j.Stats = stats
			j.FinishedAt = s.now()
			for _, a := range j.Artifacts {
				_ = os.Remove(filepath.Join(s.jobDir(j.TenantID, j.ID), "out", a.Format))
			}
			j.Artifacts = nil
		})
		return
	}

	s.mutate(t.jobID, func(j *Job) {
		j.Status = StatusSucceeded
		j.Stage = "succeeded"
		j.Progress = 100
		j.Message = "生成完成"
		if stats.NeedsReview {
			j.Status = StatusNeedsReview
			j.Stage = string(StatusNeedsReview)
			j.Message = "已生成待核验稿"
		}
		if len(stats.ExportsFailed) > 0 {
			j.Status = StatusExportIncomplete
			j.Stage = string(StatusExportIncomplete)
			j.Message = "部分格式导出失败，可下载已完成的格式"
		}
		j.Stats = stats
		j.Artifacts = artifacts
		j.FinishedAt = s.now()
	})
}

// stageProgress 把阶段映射成进度百分比。
//
// 成文阶段占大头（50-85），因为它既是耗时主体，也是用户最能感知"在动"的部分。
func stageProgress(stage string, done, total int) int {
	switch stage {
	case "queued":
		return 0
	case "parsing":
		return 10
	case "planning":
		return 30
	case "fetching":
		return 45
	case "generating":
		if total <= 0 {
			return 50
		}
		return 50 + 35*done/total
	case "verifying":
		return 90
	case "rendering":
		return 95
	case "succeeded":
		return 100
	default:
		return 0
	}
}

func stageMessage(stage string, done, total int) string {
	switch stage {
	case "parsing":
		return "正在解析材料"
	case "planning":
		return "正在生成取数计划"
	case "fetching":
		return "正在执行取数"
	case "generating":
		if total > 0 {
			return fmt.Sprintf("正在撰写章节 %d/%d", done, total)
		}
		return "正在撰写正文"
	case "verifying":
		return "正在核验数字出处"
	case "rendering":
		return "正在渲染文件"
	default:
		return "处理中"
	}
}

// MaxMaterialBytes 返回单次提交的材料总大小上限，供 HTTP 层设置请求体上限。
func (s *Service) MaxMaterialBytes() int64 { return s.maxBytes }
