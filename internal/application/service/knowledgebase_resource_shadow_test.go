package service

import (
	"reflect"
	"testing"

	"github.com/Tencent/WeKnora/internal/enterpriseaccess"
	"github.com/Tencent/WeKnora/internal/types"
)

func TestRetrievalResourceObservationUsesHydratedOwnership(t *testing.T) {
	results := []*types.SearchResult{
		{ID: "a", KnowledgeID: "local"},
		{ID: "b", KnowledgeID: "local"},
		{ID: "c", KnowledgeID: "shared", KnowledgeBaseID: "untrusted-index-value"},
		{ID: "d", KnowledgeID: "shared"},
		{ID: "missing", KnowledgeID: "shared"},
	}
	chunks := map[string]*types.Chunk{
		"a": {KnowledgeID: "local", TenantID: 7, KnowledgeBaseID: "kb-local"},
		"b": {KnowledgeID: "local", TenantID: 7, KnowledgeBaseID: "kb-local"},
		"c": {KnowledgeID: "shared", TenantID: 8, KnowledgeBaseID: "kb-shared"},
		"d": {KnowledgeID: "shared", TenantID: 7, KnowledgeBaseID: "kb-shared"},
	}
	knowledge := map[string]*types.Knowledge{
		"local":  {ID: "local", TenantID: 7, KnowledgeBaseID: "kb-local"},
		"shared": {ID: "shared", TenantID: 8, KnowledgeBaseID: "kb-shared"},
	}
	got := retrievalResourceObservation(results, chunks, knowledge)
	if !reflect.DeepEqual(got.KnowledgeBases, []enterpriseaccess.KnowledgeSource{
		{WorkspaceID: 7, KnowledgeBaseID: "kb-local"},
		{WorkspaceID: 8, KnowledgeBaseID: "kb-shared"},
	}) || got.Unknown != 2 {
		t.Fatalf("unexpected provenance: %+v", got)
	}
}
