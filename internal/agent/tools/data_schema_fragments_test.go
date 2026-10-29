package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Tencent/WeKnora/internal/types"
	"github.com/Tencent/WeKnora/internal/types/interfaces"
)

type schemaFragmentRepo struct {
	interfaces.ChunkRepository
	chunks []*types.Chunk
	calls  int
}

func (r *schemaFragmentRepo) ListPagedChunksByKnowledgeID(_ context.Context, _ uint64, _ string, p *types.Pagination, _ []types.ChunkType, _ []string, _, _, _, _ string, _ *bool) ([]*types.Chunk, int64, error) {
	r.calls++
	start := (p.Page - 1) * p.PageSize
	if start >= len(r.chunks) {
		return nil, int64(len(r.chunks)), nil
	}
	end := start + p.PageSize
	if end > len(r.chunks) {
		end = len(r.chunks)
	}
	return r.chunks[start:end], int64(len(r.chunks)), nil
}
func TestDataSchemaReadsAllFragmentsAndLegacyChunks(t *testing.T) {
	repo := &schemaFragmentRepo{chunks: []*types.Chunk{{ChunkType: types.ChunkTypeTableSummary, Content: "legacy summary"}}}
	var expected strings.Builder
	for i := 0; i < 105; i++ {
		s := fmt.Sprintf("field-%03d\n", i)
		expected.WriteString(s)
		repo.chunks = append(repo.chunks, &types.Chunk{ChunkType: types.ChunkTypeTableColumn, Content: s, ChunkIndex: i + 1})
	}
	tool := NewDataSchemaTool(&scopeKnowledgeService{knowledge: &types.Knowledge{ID: "doc", TenantID: 1}}, repo)
	result, err := tool.Execute(context.Background(), json.RawMessage(`{"knowledge_id":"doc"}`))
	if err != nil {
		t.Fatal(err)
	}
	if repo.calls < 2 || result.Data["columns"] != expected.String() {
		t.Fatalf("schema lost fragments: calls=%d columns=%v", repo.calls, result.Data["columns"])
	}
}
func TestDataSchemaReconstructsOverlap(t *testing.T) {
	repo := &schemaFragmentRepo{chunks: []*types.Chunk{
		{ChunkType: types.ChunkTypeTableSummary, Content: "摘要", StartAt: 0, EndAt: 2},
		{ChunkType: types.ChunkTypeTableColumn, Content: "金额单位：元；", StartAt: 0, EndAt: 7, ChunkIndex: 1},
		{ChunkType: types.ChunkTypeTableColumn, Content: "元；人数单位：人", StartAt: 5, EndAt: 13, ChunkIndex: 2},
	}}
	result, err := NewDataSchemaTool(&scopeKnowledgeService{knowledge: &types.Knowledge{ID: "doc"}}, repo).Execute(context.Background(), json.RawMessage(`{"knowledge_id":"doc"}`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Data["columns"] != "金额单位：元；人数单位：人" {
		t.Fatalf("overlap duplicated or lost: %v", result.Data)
	}
}
