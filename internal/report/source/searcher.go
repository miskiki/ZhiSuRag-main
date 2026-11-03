package source

import "context"

// SearchRequest 是文档车道的检索入参。
//
// 刻意不复用业务层的检索参数结构：报告模块只依赖这个窄接口，
// 业务实现由容器在装配时注入，避免 report 反向依赖 application 层。
type SearchRequest struct {
	Query        string
	KnowledgeIDs []string
	TopK         int
	Threshold    float64
}

// SearchHit 是一条检索命中。
type SearchHit struct {
	ChunkID     string
	KnowledgeID string
	DocTitle    string
	Content     string
	Score       float64
}

// Searcher 是文档车道依赖的唯一外部能力。
type Searcher interface {
	Search(ctx context.Context, req SearchRequest) ([]SearchHit, error)
}
