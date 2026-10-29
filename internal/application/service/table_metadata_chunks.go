package service

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"github.com/Tencent/WeKnora/internal/infrastructure/chunker"
	"github.com/Tencent/WeKnora/internal/models/embedding"
	"github.com/Tencent/WeKnora/internal/types"
	"github.com/google/uuid"
)

var tableFieldHeading = regexp.MustCompile(`(?m)^(?:\*\*[^\n]+\*\*[^\n]*|#{1,6}[ \t]+[^\n]+)[\r]?$`)

// buildTableMetadataChunks retains literal source slices; context is separate so
// schema tools can reconstruct descriptions without repeated titles/overlaps.
func buildTableMetadataChunks(ctx context.Context, r *extractionResources, summary, columns string, budget embedding.InputBudget) ([]*types.Chunk, error) {
	cc := types.ChunkingConfig{}
	if r.knowledgeBase != nil {
		overrides, err := r.knowledge.ProcessOverrides()
		if err != nil {
			return nil, err
		}
		cc = ResolveProcessConfig(r.knowledgeBase, overrides).ChunkingConfig
	}
	cfg := buildSplitterConfigFromChunking(cc)
	limit := budget.Limit
	if cc.TokenLimit > 0 && cc.TokenLimit < limit {
		limit = cc.TokenLimit
	}
	if limit <= 0 || budget.Count == nil {
		return nil, fmt.Errorf("invalid table embedding budget")
	}
	var chunks []*types.Chunk
	for _, doc := range []struct {
		kind types.ChunkType
		text string
	}{{types.ChunkTypeTableSummary, summary}, {types.ChunkTypeTableColumn, columns}} {
		source := chunker.NormalizeLineEndings(doc.text)
		runes := []rune(source)
		boundaries := []int{0}
		if doc.kind == types.ChunkTypeTableColumn {
			for _, match := range tableFieldHeading.FindAllStringIndex(source, -1) {
				pos := len([]rune(source[:match[0]]))
				if pos > 0 {
					boundaries = append(boundaries, pos)
				}
			}
		}
		boundaries = append(boundaries, len(runes))
		for section := 0; section+1 < len(boundaries); section++ {
			start, end := boundaries[section], boundaries[section+1]
			text := string(runes[start:end])
			if strings.TrimSpace(text) == "" {
				continue
			}
			header := strings.TrimSpace(r.knowledge.Title)
			firstLine := strings.SplitN(text, "\n", 2)[0]
			if doc.kind == types.ChunkTypeTableColumn && tableFieldHeading.MatchString(firstLine) {
				// Keep the field identity first if a very long document title
				// forces us to shorten the repeated context.
				header = firstLine + "\n" + header
			}
			// Long table/field names remain intact in Content. Only their repeated
			// context copy is shortened to leave room for the source text.
			for header != "" {
				n, err := budget.Count(ctx, header+"\n\n")
				if err != nil {
					return nil, err
				}
				if n <= limit/3 {
					break
				}
				h := []rune(header)
				header = string(h[:len(h)/2])
			}
			var appendSlice func(int, int) error
			appendSlice = func(a, b int) error {
				if err := ctx.Err(); err != nil {
					return err
				}
				c := &types.Chunk{ID: uuid.NewString(), TenantID: r.knowledge.TenantID, KnowledgeID: r.knowledge.ID, KnowledgeBaseID: r.knowledge.KnowledgeBaseID, Content: string(runes[a:b]), ContextHeader: header, StartAt: a, EndAt: b, ChunkIndex: len(chunks), ChunkType: doc.kind, IsEnabled: true, Status: int(types.ChunkStatusStored)}
				n, err := budget.Count(ctx, c.EmbeddingContent())
				if err != nil {
					return err
				}
				if n <= limit && b-a <= cfg.ChunkSize {
					chunks = append(chunks, c)
					return nil
				}
				if b-a <= 1 {
					return fmt.Errorf("table embedding input cannot fit token budget %d", limit)
				}
				cut := a + (b-a)/2
				// Prefer a nearby paragraph/word boundary without permitting an empty half.
				for j := cut; j > a+(b-a)/4; j-- {
					if unicode.IsSpace(runes[j-1]) || strings.ContainsRune("。；，", runes[j-1]) {
						cut = j
						break
					}
				}
				if err := appendSlice(a, cut); err != nil {
					return err
				}
				return appendSlice(cut, b)
			}
			for _, part := range chunker.Split(text, cfg) {
				if err := appendSlice(start+part.Start, start+part.End); err != nil {
					return nil, err
				}
			}
		}
	}
	summaryID := ""
	for i, c := range chunks {
		if c.ChunkType == types.ChunkTypeTableSummary && summaryID == "" {
			summaryID = c.ID
		}
		if c.ChunkType == types.ChunkTypeTableColumn {
			c.ParentChunkID = summaryID
		}
		if i > 0 {
			c.PreChunkID = chunks[i-1].ID
			chunks[i-1].NextChunkID = c.ID
		}
	}
	return chunks, nil
}
