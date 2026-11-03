// Package narrative 实现报告取数的文档车道。
//
// 职责边界很窄：把若干检索词换成一批带出处的原文片段，并按相关性收敛数量。
// 它不写报告、不做判断、不决定哪句话该引用哪段——那些属于撰写与核验阶段。
package narrative

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/Tencent/WeKnora/internal/report/source"
)

const (
	defaultTopK          = 10
	defaultMaxChunks     = 20
	defaultQuoteMaxRunes = 500
)

// Options 控制单次取数。
type Options struct {
	// Queries 是本次章节的检索词。按章节生成 2-3 条通常优于把用户原话直接丢进去。
	Queries []string
	// KnowledgeIDs 限定检索范围，为空时由 Searcher 的默认范围决定。
	KnowledgeIDs []string
	// TopK 是单条查询的召回数量。
	TopK int
	// Threshold 是相似度阈值。
	Threshold float64
	// MaxChunks 是本次最多保留的分块数，控制进入提示词的上下文体积。
	MaxChunks int
	// QuoteMaxRunes 是原文片段的最大字符数，超出截断。
	QuoteMaxRunes int
}

func (o Options) withDefaults() Options {
	if o.TopK <= 0 {
		o.TopK = defaultTopK
	}
	if o.MaxChunks <= 0 {
		o.MaxChunks = defaultMaxChunks
	}
	if o.QuoteMaxRunes <= 0 {
		o.QuoteMaxRunes = defaultQuoteMaxRunes
	}
	return o
}

// Retriever 是文档车道实现。
type Retriever struct {
	searcher source.Searcher
}

// New 构造文档车道。searcher 为空时返回的 Retriever 会在 Collect 时报错，
// 而不是静默返回空结果——静默空结果会让报告少一整节而无人察觉。
func New(searcher source.Searcher) *Retriever {
	return &Retriever{searcher: searcher}
}

// Collect 执行检索并返回去重后的文档证据。
//
// 无命中不是错误：材料里确实没有相关内容是正常结果，调用方应据此走"材料
// 未提供"的披露流程，而不是重试或报错。
func (r *Retriever) Collect(ctx context.Context, opt Options) ([]source.Evidence, error) {
	if r == nil || r.searcher == nil {
		return nil, fmt.Errorf("narrative: 未配置检索器")
	}
	if len(opt.Queries) == 0 {
		return nil, fmt.Errorf("narrative: 至少需要一个检索词")
	}
	opt = opt.withDefaults()

	best := make(map[string]source.Evidence, opt.MaxChunks*2)
	for _, q := range opt.Queries {
		q = strings.TrimSpace(q)
		if q == "" {
			continue
		}
		hits, err := r.searcher.Search(ctx, source.SearchRequest{
			Query:        q,
			KnowledgeIDs: opt.KnowledgeIDs,
			TopK:         opt.TopK,
			Threshold:    opt.Threshold,
		})
		if err != nil {
			return nil, fmt.Errorf("narrative: 检索 %q 失败: %w", q, err)
		}
		for _, h := range hits {
			// 缺少分块 ID 或正文的命中无法回查，也无法进入台账，
			// 直接跳过而不是造一条残缺证据。
			if strings.TrimSpace(h.ChunkID) == "" || strings.TrimSpace(h.Content) == "" {
				continue
			}
			e := source.Evidence{
				Kind:     source.EvidenceChunk,
				DocID:    h.KnowledgeID,
				DocTitle: h.DocTitle,
				ChunkID:  h.ChunkID,
				Quote:    truncateRunes(h.Content, opt.QuoteMaxRunes),
				Score:    h.Score,
			}
			if prev, ok := best[h.ChunkID]; !ok || e.Score > prev.Score {
				best[h.ChunkID] = e
			}
		}
	}

	out := make([]source.Evidence, 0, len(best))
	for _, e := range best {
		out = append(out, e)
	}
	// 分数降序；同分时按分块 ID 排序，保证结果稳定可复现。
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].ChunkID < out[j].ChunkID
	})
	if len(out) > opt.MaxChunks {
		out = out[:opt.MaxChunks]
	}
	return out, nil
}

// truncateRunes 按字符（而非字节）截断，避免把中文切成半个字。
func truncateRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	if max == 1 {
		return "…"
	}
	return string(runes[:max-1]) + "…"
}
