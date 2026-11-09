package app

import (
	"context"
	"strings"

	"github.com/Tencent/WeKnora/internal/report/doc"
	"github.com/Tencent/WeKnora/internal/report/render"
	"github.com/Tencent/WeKnora/internal/types"
)

// ChatSnapshot returns the completed task as the editable report for its reply.
func (s *Service) ChatSnapshot(ctx context.Context, tenant uint64, messageID string) (*types.ReportSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job := s.jobs[messageID]
	if job == nil || job.OwnerUserID == "" || !jobVisible(ctx, job, tenant) ||
		(job.Status != StatusSucceeded && job.Status != StatusNeedsReview && job.Status != StatusExportIncomplete) {
		return nil, ErrNotFound
	}
	report, err := readCompiledReport(s.jobDir(tenant, messageID), job.Revision)
	if err != nil {
		return nil, err
	}
	return documentSnapshot(report.Document, job.Request.TemplateID)
}

var markdownLiteral = strings.NewReplacer(
	"\\", "\\\\", "<", "\\<", "*", "\\*", "_", "\\_", "[", "\\[", "]", "\\]", "\x60", "\\\x60", "#", "\\#", "|", "\\|",
)

func documentSnapshot(document doc.ReportDocument, templateID string) (*types.ReportSnapshot, error) {
	var paragraphs []string
	var counts [4]int
	for _, block := range document.Blocks {
		switch block.Type {
		case doc.BlockHeading:
			level := block.Level
			counts[level]++
			clear(counts[level+1:])
			paragraphs = append(paragraphs, strings.Repeat("#", level+1)+" "+render.HeadingOrdinal(level, counts[level])+markdownLiteral.Replace(block.Text))
		case doc.BlockParagraph:
			var p strings.Builder
			p.WriteString(markdownLiteral.Replace(block.Lead))
			for _, span := range block.Spans {
				p.WriteString(markdownLiteral.Replace(span.Text))
			}
			paragraphs = append(paragraphs, p.String())
		case doc.BlockCallout:
			paragraphs = append(paragraphs, markdownLiteral.Replace(block.Text))
		case doc.BlockTable:
			// Older task revisions stored verified figures as table blocks.
			for _, row := range block.Rows {
				var facts []string
				for i, value := range row {
					facts = append(facts, block.Headers[i]+"为"+value)
				}
				paragraphs = append(paragraphs, markdownLiteral.Replace(strings.Join(facts, "，")+"。"))
			}
		}
	}
	return types.NewReportSnapshot(document.Title, strings.Join(paragraphs, "\n\n"), templateID)
}
