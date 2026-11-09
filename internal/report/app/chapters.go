package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Tencent/WeKnora/internal/report/doc"
	"github.com/Tencent/WeKnora/internal/report/verify"
)

var ErrRevisionConflict = errors.New("报告版本已更新，请刷新后重试")

type ChapterInfo struct {
	Index int    `json:"index"`
	Title string `json:"title"`
}

type ChaptersView struct {
	Revision int            `json:"revision"`
	Chapters []ChapterInfo  `json:"chapters"`
	Text     string         `json:"text,omitempty"`
	History  []RevisionInfo `json:"history,omitempty"`
}

type RevisionInfo struct {
	Revision  int        `json:"revision"`
	Artifacts []Artifact `json:"artifacts"`
}

type ChapterEdit struct {
	Index    int    `json:"index"`
	Revision int    `json:"revision"`
	Text     string `json:"text"`
}

func chapterBoundaries(d doc.ReportDocument) ([]ChapterInfo, []int) {
	var chapters []ChapterInfo
	var starts []int
	for i, block := range d.Blocks {
		if block.Type == doc.BlockHeading && block.Level == 1 {
			chapters = append(chapters, ChapterInfo{Index: len(chapters), Title: block.Text})
			starts = append(starts, i+1)
		}
	}
	return chapters, append(starts, len(d.Blocks)+1)
}

func (s *Service) Chapters(ctx context.Context, tenant uint64, id string, index *int) (ChaptersView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil || !jobVisible(ctx, j, tenant) {
		return ChaptersView{}, ErrNotFound
	}
	frozen, err := readCompiledReport(s.jobDir(tenant, id), j.Revision)
	if err != nil {
		return ChaptersView{}, ErrNotFound
	}
	chapters, starts := chapterBoundaries(frozen.Document)
	out := ChaptersView{Revision: max(1, j.Revision), Chapters: chapters}
	if index == nil {
		for revision := out.Revision - 1; revision >= 1; revision-- {
			path := filepath.Join(s.jobDir(tenant, id), artifactDir(revision))
			if artifacts := readArtifactManifest(path); len(artifacts) > 0 {
				out.History = append(out.History, RevisionInfo{Revision: revision, Artifacts: artifacts})
			}
		}
		return out, nil
	}
	i := *index
	if i < 0 || i >= len(chapters) {
		return ChaptersView{}, ErrNotFound
	}
	var paragraphs []string
	for _, b := range frozen.Document.Blocks[starts[i] : starts[i+1]-1] {
		if b.Type == doc.BlockParagraph {
			var text strings.Builder
			text.WriteString(b.Lead)
			for _, span := range b.Spans {
				text.WriteString(span.Text)
			}
			paragraphs = append(paragraphs, text.String())
		}
	}
	out.Text = strings.Join(paragraphs, "\n\n")
	return out, nil
}

func (s *Service) EditChapter(ctx context.Context, tenant uint64, id string, edit ChapterEdit) (View, error) {
	text := strings.TrimSpace(edit.Text)
	if text == "" || utf8.RuneCountInString(text) > 20000 {
		return View{}, invalid("章节正文需为 1 至 20000 字符")
	}
	for _, n := range verify.ExtractNumbers(text) {
		if !n.Exempt {
			return View{}, invalid("编辑仅接受分析文字。数值由已核验的指标表统一维护")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.jobs[id]
	if j == nil || j.OwnerUserID == "" || !jobVisible(ctx, j, tenant) {
		return View{}, ErrNotFound
	}
	if edit.Revision != max(1, j.Revision) {
		return View{}, ErrRevisionConflict
	}
	if _, running := s.cancels[id]; running || !j.Status.Terminal() {
		return View{}, invalid("报告正在生成，暂不能修改章节")
	}
	select {
	case <-s.closed:
		return View{}, ErrClosed
	default:
	}
	if len(s.queue) >= cap(s.queue) {
		return View{}, ErrQueueFull
	}
	dir := s.jobDir(tenant, id)
	frozen, err := readCompiledReport(dir, j.Revision)
	if err != nil || !frozen.Document.Structured {
		return View{}, ErrNotFound
	}
	chapters, starts := chapterBoundaries(frozen.Document)
	i := edit.Index
	if i < 0 || i >= len(chapters) {
		return View{}, ErrNotFound
	}
	blocks := make([]doc.Block, 0, len(frozen.Document.Blocks))
	blocks = append(blocks, frozen.Document.Blocks[:starts[i]]...)
	for _, line := range strings.Split(text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			blocks = append(blocks, doc.Block{Type: doc.BlockParagraph, Spans: []doc.Span{{Text: line}}})
		}
	}
	for _, block := range frozen.Document.Blocks[starts[i] : starts[i+1]-1] {
		if block.Type != doc.BlockParagraph {
			blocks = append(blocks, block)
		}
	}
	blocks = append(blocks, frozen.Document.Blocks[starts[i+1]-1:]...)
	frozen.Document.Blocks = blocks
	if err := frozen.Document.Validate(); err != nil {
		return View{}, invalid("%s", err)
	}
	next := copyJob(j)
	next.Revision = edit.Revision + 1
	next.RetryExports = true
	next.Status, next.Stage, next.Message, next.Error = StatusQueued, "queued", "已保存修订，等待重新导出", ""
	next.Artifacts = nil
	next.FinishedAt = time.Time{}
	if err := saveCompiledReport(dir, next.Revision, frozen); err != nil {
		return View{}, err
	}
	if err := s.persist(&next); err != nil {
		return View{}, err
	}
	select {
	case s.queue <- &task{jobID: id, tenantID: tenant}:
		*j = next
	default:
		if err := s.persist(j); err != nil {
			return View{}, err
		}
		return View{}, ErrQueueFull
	}
	return j.view(), nil
}
