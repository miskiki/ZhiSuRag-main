// Package source 定义报告取数的证据模型与台账。
//
// 报告的可信度取决于"每个数字能不能被独立复核"。因此取数阶段产出的不是
// 一段文本，而是一条条带出处的证据：SQL 证据保留可重放的语句，文档证据
// 保留可回查的分块与原文片段。撰写阶段再把证据绑定到正文片段上。
package source

import (
	"fmt"
	"strconv"
	"strings"
	"sync"
)

// EvidenceKind 区分证据来源类型。
type EvidenceKind string

const (
	// EvidenceSQL 表示来自表格聚合的结果。
	EvidenceSQL EvidenceKind = "sql"
	// EvidenceChunk 表示来自文档检索的原文片段。
	EvidenceChunk EvidenceKind = "chunk"
)

// SourceKind 描述一条断言的整体来源构成。
type SourceKind string

const (
	SourceSQL   SourceKind = "sql"
	SourceChunk SourceKind = "chunk"
	SourceMixed SourceKind = "mixed"
)

// maxEvidencePerClaim 与契约 v1 的 3.2 节一致。
const maxEvidencePerClaim = 20

// Evidence 是一条可取证的原始材料。
//
// 刻意用一个结构承载两类来源：报告里同一段落经常同时引用 SQL 数字与文档
// 判断，若拆成两个类型，核验时要在两处各写一遍匹配逻辑。
type Evidence struct {
	ID   string       `json:"id"`
	Kind EvidenceKind `json:"kind"`
	// Value 是该证据提供的数值。文档证据通常为空。
	Value *float64 `json:"value,omitempty"`

	// —— kind = sql ——
	QueryID  string `json:"query_id,omitempty"`
	SQL      string `json:"sql,omitempty"`
	Source   string `json:"source,omitempty"`
	RowIndex *int   `json:"row_index,omitempty"`
	Column   string `json:"column,omitempty"`
	// ResultColumns / ResultRows 是查询结果集，供表格类断言逐格核验。
	// 单条 SQL 只产出一条证据而不是每格一条：一张 10×3 的表若逐格建档
	// 会直接撞上单条断言最多 20 条证据的上限。
	ResultColumns []string        `json:"result_columns,omitempty"`
	ResultRows    [][]interface{} `json:"result_rows,omitempty"`

	// —— kind = chunk ——
	DocID    string  `json:"doc_id,omitempty"`
	DocTitle string  `json:"doc_title,omitempty"`
	ChunkID  string  `json:"chunk_id,omitempty"`
	Quote    string  `json:"quote,omitempty"`
	Score    float64 `json:"score,omitempty"`
}

// Validate 检查证据自身是否完整。缺字段的证据比没有证据更危险：
// 它会让核验以为"有出处"，而实际上无法回查。
func (e Evidence) Validate() error {
	switch e.Kind {
	case EvidenceSQL:
		if strings.TrimSpace(e.QueryID) == "" {
			return fmt.Errorf("source: SQL 证据缺少查询编号")
		}
		if strings.TrimSpace(e.SQL) == "" {
			return fmt.Errorf("source: SQL 证据缺少 SQL 语句")
		}
		// 结果集与列名必须成对出现，否则核验时无法定位单元格。
		if len(e.ResultRows) > 0 {
			if len(e.ResultColumns) == 0 {
				return fmt.Errorf("source: SQL 证据有结果集但缺少列名")
			}
			for i, row := range e.ResultRows {
				if len(row) != len(e.ResultColumns) {
					return fmt.Errorf("source: SQL 证据第 %d 行列数与列名数不符（%d vs %d）",
						i+1, len(row), len(e.ResultColumns))
				}
			}
		}
	case EvidenceChunk:
		if strings.TrimSpace(e.ChunkID) == "" {
			return fmt.Errorf("source: 文档证据缺少分块 ID")
		}
		if strings.TrimSpace(e.DocID) == "" {
			return fmt.Errorf("source: 文档证据缺少文档 ID")
		}
		if strings.TrimSpace(e.Quote) == "" {
			return fmt.Errorf("source: 文档证据缺少原文片段")
		}
	default:
		return fmt.Errorf("source: 未知的证据类型 %q", e.Kind)
	}
	return nil
}

// dedupeKey 用于合并重复证据。同一分块被多个查询命中、或同一条 SQL 的
// 同一列被多次引用时，台账里只应保留一条，否则报告里会冒出多个互相独立
// 的"出处"，核验与展示都无法归并。
func (e Evidence) dedupeKey() string {
	if e.Kind == EvidenceChunk {
		return "chunk|" + e.ChunkID
	}
	row := ""
	if e.RowIndex != nil {
		row = strconv.Itoa(*e.RowIndex)
	}
	return "sql|" + e.QueryID + "|" + e.Column + "|" + row
}

// Claim 是一条可以被独立核验的断言，粒度是句子级。
type Claim struct {
	Key        string     `json:"key"`
	Section    string     `json:"section"`
	Text       string     `json:"text"`
	SourceKind SourceKind `json:"source_kind"`
	Evidence   []Evidence `json:"evidence"`
}

// deriveSourceKind 由证据构成推断来源类型。
func deriveSourceKind(list []Evidence) SourceKind {
	hasSQL, hasChunk := false, false
	for _, e := range list {
		switch e.Kind {
		case EvidenceSQL:
			hasSQL = true
		case EvidenceChunk:
			hasChunk = true
		}
	}
	switch {
	case hasSQL && hasChunk:
		return SourceMixed
	case hasSQL:
		return SourceSQL
	case hasChunk:
		return SourceChunk
	default:
		return ""
	}
}

// Ledger 是一次报告生成过程中的证据与断言台账。
type Ledger struct {
	mu sync.RWMutex

	evidence  map[string]Evidence
	evidenceO []string
	byDedupe  map[string]string

	claims map[string]Claim
	claimO []string

	seq int
}

// NewLedger 创建空台账。
func NewLedger() *Ledger {
	return &Ledger{
		evidence: make(map[string]Evidence),
		byDedupe: make(map[string]string),
		claims:   make(map[string]Claim),
	}
}

// AddEvidence 登记一条证据并返回其 ID。
//
// 重复登记同一来源时复用已有 ID，不新增条目——调用方可以放心地对同一分块
// 反复登记，不必自己做去重。
func (l *Ledger) AddEvidence(e Evidence) (string, error) {
	if err := e.Validate(); err != nil {
		return "", err
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	key := e.dedupeKey()
	if id, ok := l.byDedupe[key]; ok {
		// 保留较高分：同一分块被不同查询命中时，得分高的那次更能代表相关性。
		if existing, ok := l.evidence[id]; ok && e.Score > existing.Score {
			existing.Score = e.Score
			l.evidence[id] = existing
		}
		return id, nil
	}

	if e.ID == "" {
		l.seq++
		e.ID = "ev_" + strconv.Itoa(l.seq)
	}
	if _, dup := l.evidence[e.ID]; dup {
		return "", fmt.Errorf("source: 证据 ID %q 已存在", e.ID)
	}

	l.evidence[e.ID] = e
	l.evidenceO = append(l.evidenceO, e.ID)
	l.byDedupe[key] = e.ID
	return e.ID, nil
}

// AddDerived 记录一个派生字段的计算结果。
//
// 派生值（占比、差值等）不是从材料里直接查来的，但它由已取证的字段
// 按固定计算式算出，同样可复算。不记录的话，核验会把它当成
// 「凭空冒出来的数字」把整段正文删掉——实测会让报告里所有含占比的
// 段落消失。
func (l *Ledger) AddDerived(key, expr string, v float64) (string, error) {
	ev := Evidence{
		Kind:    EvidenceSQL,
		QueryID: "derived:" + key,
		SQL:     "derived: " + expr,
		Source:  "derived",
		Value:   &v,
	}
	return l.AddEvidence(ev)
}

// AddClaim 登记一条断言。声明了来源类型时必须与证据实际构成一致，
// 这是"文档型章节不得引用 SQL 证据"规则的落点。
func (l *Ledger) AddClaim(c Claim) error {
	if strings.TrimSpace(c.Key) == "" {
		return fmt.Errorf("source: 断言缺少 key")
	}
	if strings.TrimSpace(c.Section) == "" {
		return fmt.Errorf("source: 断言 %s 缺少所属章节", c.Key)
	}
	if len(c.Evidence) == 0 {
		return fmt.Errorf("source: 断言 %s 没有任何证据", c.Key)
	}
	if len(c.Evidence) > maxEvidencePerClaim {
		return fmt.Errorf("source: 断言 %s 的证据超过 %d 条", c.Key, maxEvidencePerClaim)
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	for i, e := range c.Evidence {
		if e.ID == "" {
			return fmt.Errorf("source: 断言 %s 的第 %d 条证据没有先登记", c.Key, i+1)
		}
		if _, ok := l.evidence[e.ID]; !ok {
			return fmt.Errorf("source: 断言 %s 引用了不存在的证据 %s", c.Key, e.ID)
		}
	}

	derived := deriveSourceKind(c.Evidence)
	if c.SourceKind != "" && c.SourceKind != derived {
		return fmt.Errorf("source: 断言 %s 声明的来源类型 %q 与证据实际构成 %q 不符",
			c.Key, c.SourceKind, derived)
	}
	c.SourceKind = derived

	if _, dup := l.claims[c.Key]; dup {
		return fmt.Errorf("source: 断言 key %q 重复", c.Key)
	}

	l.claims[c.Key] = c
	l.claimO = append(l.claimO, c.Key)
	return nil
}

// Evidence 按 ID 取证据。
func (l *Ledger) Evidence(id string) (Evidence, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	e, ok := l.evidence[id]
	return e, ok
}

// Claim 按 key 取断言。
func (l *Ledger) Claim(key string) (Claim, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	c, ok := l.claims[key]
	return c, ok
}

// EvidenceList 按登记顺序返回全部证据。
func (l *Ledger) EvidenceList() []Evidence {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := make([]Evidence, 0, len(l.evidenceO))
	for _, id := range l.evidenceO {
		out = append(out, l.evidence[id])
	}
	return out
}

// Claims 按登记顺序返回全部断言。
func (l *Ledger) Claims() []Claim {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := make([]Claim, 0, len(l.claimO))
	for _, k := range l.claimO {
		out = append(out, l.claims[k])
	}
	return out
}

// ValuePool 返回全部 SQL 证据提供的数值，供核验阶段做数字对账。
func (l *Ledger) ValuePool() []float64 {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := make([]float64, 0, len(l.evidenceO))
	for _, id := range l.evidenceO {
		if v := l.evidence[id].Value; v != nil {
			out = append(out, *v)
		}
	}
	return out
}
