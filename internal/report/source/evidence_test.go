package source

import (
	"strings"
	"testing"
)

func validSQL() Evidence {
	return Evidence{
		Kind:    EvidenceSQL,
		QueryID: "q1",
		SQL:     `SELECT SUM(户数) FROM k_d1`,
		Source:  "数据材料一.xlsx",
		Column:  "h",
	}
}

func validChunk() Evidence {
	return Evidence{
		Kind:     EvidenceChunk,
		DocID:    "d2",
		DocTitle: "政策说明.docx",
		ChunkID:  "chunk-1847",
		Quote:    "统计口径以国家防止返贫监测系统为准",
	}
}

func TestAddEvidenceAssignsID(t *testing.T) {
	l := NewLedger()
	id, err := l.AddEvidence(validChunk())
	if err != nil {
		t.Fatalf("AddEvidence 失败: %v", err)
	}
	if id == "" {
		t.Fatal("应自动分配证据 ID")
	}
	if _, ok := l.Evidence(id); !ok {
		t.Error("按 ID 取不到刚加入的证据")
	}
}

func TestAddEvidenceValidates(t *testing.T) {
	cases := []struct {
		name string
		e    Evidence
		want string
	}{
		{"未知类型", Evidence{Kind: "csv"}, "类型"},
		{"sql 缺查询编号", Evidence{Kind: EvidenceSQL, SQL: "SELECT 1"}, "查询编号"},
		{"sql 缺语句", Evidence{Kind: EvidenceSQL, QueryID: "q1"}, "SQL"},
		{"chunk 缺分块 ID", Evidence{Kind: EvidenceChunk, DocID: "d1", Quote: "x"}, "分块"},
		{"chunk 缺文档 ID", Evidence{Kind: EvidenceChunk, ChunkID: "c1", Quote: "x"}, "文档"},
		{"chunk 缺原文", Evidence{Kind: EvidenceChunk, DocID: "d1", ChunkID: "c1"}, "原文"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewLedger().AddEvidence(tc.e)
			if err == nil {
				t.Fatalf("应拒绝: %+v", tc.e)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("错误信息应包含 %q，实际: %v", tc.want, err)
			}
		})
	}
}

// TestAddEvidenceDedupes 同一分块被多次检索命中时，台账里只应留一条，
// 否则报告里同一段话会出现多个互相独立的"出处"，核验时无法归并。
func TestAddEvidenceDedupes(t *testing.T) {
	l := NewLedger()
	first, err := l.AddEvidence(validChunk())
	if err != nil {
		t.Fatal(err)
	}
	dup := validChunk()
	dup.Quote = "同一分块的另一种截断"
	second, err := l.AddEvidence(dup)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Errorf("同一分块应复用 ID：%s vs %s", first, second)
	}
	if len(l.EvidenceList()) != 1 {
		t.Errorf("去重后条目数 = %d, want 1", len(l.EvidenceList()))
	}
}

func TestAddClaimRequiresExistingEvidence(t *testing.T) {
	l := NewLedger()
	err := l.AddClaim(Claim{
		Key:      "c1",
		Section:  "sec_overview",
		Text:     "全省脱贫人口 28.71 万人",
		Evidence: []Evidence{validChunk()}, // 未先入库，ID 为空
	})
	if err == nil {
		t.Fatal("未入库的证据应被拒绝")
	}
}

func TestAddClaimDerivesSourceKind(t *testing.T) {
	l := NewLedger()
	sqlID, _ := l.AddEvidence(validSQL())
	chunkID, _ := l.AddEvidence(validChunk())

	if err := l.AddClaim(Claim{Key: "c1", Section: "s1", Text: "x",
		Evidence: []Evidence{withID(validSQL(), sqlID)}}); err != nil {
		t.Fatalf("纯 SQL 断言失败: %v", err)
	}
	if err := l.AddClaim(Claim{Key: "c2", Section: "s1", Text: "y",
		Evidence: []Evidence{withID(validChunk(), chunkID)}}); err != nil {
		t.Fatalf("纯 chunk 断言失败: %v", err)
	}
	if err := l.AddClaim(Claim{Key: "c3", Section: "s1", Text: "z",
		Evidence: []Evidence{withID(validSQL(), sqlID), withID(validChunk(), chunkID)}}); err != nil {
		t.Fatalf("混合断言失败: %v", err)
	}

	for key, want := range map[string]SourceKind{
		"c1": SourceSQL, "c2": SourceChunk, "c3": SourceMixed,
	} {
		c, ok := l.Claim(key)
		if !ok {
			t.Fatalf("取不到断言 %s", key)
		}
		if c.SourceKind != want {
			t.Errorf("%s.SourceKind = %q, want %q", key, c.SourceKind, want)
		}
	}
}

func TestAddClaimRejectsDeclaredKindMismatch(t *testing.T) {
	l := NewLedger()
	id, _ := l.AddEvidence(validSQL())
	err := l.AddClaim(Claim{
		Key: "c1", Section: "s1", Text: "x",
		SourceKind: SourceChunk, // 声明为文档来源，实际是 SQL
		Evidence:   []Evidence{withID(validSQL(), id)},
	})
	if err == nil {
		t.Fatal("来源类型与证据不符时应拒绝")
	}
	if !strings.Contains(err.Error(), "来源") {
		t.Errorf("错误信息应说明来源类型问题，实际: %v", err)
	}
}

func TestAddClaimRejectsEmptyOrTooManyEvidence(t *testing.T) {
	l := NewLedger()
	if err := l.AddClaim(Claim{Key: "c1", Section: "s1", Text: "x"}); err == nil {
		t.Error("无证据的断言应被拒绝")
	}

	ids := make([]Evidence, 0, maxEvidencePerClaim+1)
	for i := 0; i <= maxEvidencePerClaim; i++ {
		e := validChunk()
		e.ChunkID = strings.Repeat("c", i+1)
		id, err := l.AddEvidence(e)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, withID(e, id))
	}
	if err := l.AddClaim(Claim{Key: "c2", Section: "s1", Text: "x", Evidence: ids}); err == nil {
		t.Error("超量证据的断言应被拒绝")
	}
}

func TestLedgerValuePoolOnlySQL(t *testing.T) {
	l := NewLedger()
	e := validSQL()
	v := 287100.0
	e.Value = &v
	if _, err := l.AddEvidence(e); err != nil {
		t.Fatal(err)
	}
	if _, err := l.AddEvidence(validChunk()); err != nil {
		t.Fatal(err)
	}

	pool := l.ValuePool()
	if len(pool) != 1 || pool[0] != 287100 {
		t.Errorf("ValuePool = %v, want [287100]", pool)
	}
}

func TestLedgerPreservesOrder(t *testing.T) {
	l := NewLedger()
	for _, k := range []string{"c1", "c2", "c3"} {
		id, _ := l.AddEvidence(validChunk())
		if err := l.AddClaim(Claim{Key: k, Section: "s1", Text: k,
			Evidence: []Evidence{withID(validChunk(), id)}}); err != nil {
			t.Fatal(err)
		}
	}
	got := l.Claims()
	want := []string{"c1", "c2", "c3"}
	for i, c := range got {
		if c.Key != want[i] {
			t.Errorf("第 %d 条断言 = %s, want %s（顺序应保持插入序）", i, c.Key, want[i])
		}
	}
}

func TestLedgerRejectsDuplicateClaimKey(t *testing.T) {
	l := NewLedger()
	id, _ := l.AddEvidence(validChunk())
	c := Claim{Key: "c1", Section: "s1", Text: "x", Evidence: []Evidence{withID(validChunk(), id)}}
	if err := l.AddClaim(c); err != nil {
		t.Fatal(err)
	}
	if err := l.AddClaim(c); err == nil {
		t.Error("重复的断言键应被拒绝")
	}
}

func withID(e Evidence, id string) Evidence {
	e.ID = id
	return e
}
