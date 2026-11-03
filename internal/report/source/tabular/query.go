package tabular

import (
	"context"
	"fmt"
	"math/big"
	"strings"
	"time"
	"unicode"
)

// 查询默认值与上限。
const (
	defaultQueryTimeout = 15 * time.Second
	defaultMaxRows      = 1000
	hardMaxRows         = 10000
)

// QueryOptions 控制单次查询的执行约束。
type QueryOptions struct {
	// Timeout 是单次查询超时，<=0 时取 15s。
	Timeout time.Duration
	// MaxRows 是返回行数上限，<=0 时取 1000，超过 10000 按 10000 处理。
	MaxRows int
}

func (o QueryOptions) withDefaults() QueryOptions {
	if o.Timeout <= 0 {
		o.Timeout = defaultQueryTimeout
	}
	if o.MaxRows <= 0 {
		o.MaxRows = defaultMaxRows
	}
	if o.MaxRows > hardMaxRows {
		o.MaxRows = hardMaxRows
	}
	return o
}

// QueryResult 是一次查询的结果。
type QueryResult struct {
	Columns   []string        `json:"columns"`
	Rows      [][]interface{} `json:"rows"`
	RowCount  int             `json:"row_count"`
	Truncated bool            `json:"truncated"`
	ElapsedMs int64           `json:"elapsed_ms"`
	SQL       string          `json:"sql"`
}

// Query 执行一条只读查询。
//
// 三重防护，任何一层单独失效都不至于造成损害：
//  1. 语句校验：只放行 SELECT / WITH，出现写操作关键字直接拒绝；
//  2. 连接级限制：库文件打开后关闭 external access，read_csv 之类读不到宿主文件；
//  3. 执行约束：超时 + 行数上限，避免一条失控查询拖垮整个进程。
func (s *Store) Query(ctx context.Context, ref Ref, sqlText string, opt QueryOptions) (QueryResult, error) {
	if err := validateReadOnly(sqlText); err != nil {
		return QueryResult{}, err
	}
	opt = opt.withDefaults()
	started := time.Now()

	path := s.dbPath(ref)
	lk := s.lockFor(path)
	lk.Lock()
	defer lk.Unlock()

	db, err := s.acquire(path)
	if err != nil {
		return QueryResult{}, err
	}

	// 未物化的文件不允许查询：否则 sql.Open 会凭空建一个空库，
	// 查询返回空结果，报告里就会静默出现"0 户"这种假数据。
	meta, err := readMeta(ctx, db, ref.key())
	if err != nil {
		return QueryResult{}, err
	}
	if meta == nil {
		return QueryResult{}, fmt.Errorf("tabular: 文件 %s 尚未物化，无法查询", ref.KnowledgeID)
	}

	qctx, cancel := context.WithTimeout(ctx, opt.Timeout)
	defer cancel()

	rows, err := db.QueryContext(qctx, sqlText)
	if err != nil {
		return QueryResult{}, wrapQueryErr(qctx, err, opt.Timeout)
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return QueryResult{}, fmt.Errorf("tabular: 读取结果列失败: %w", err)
	}

	out := QueryResult{Columns: cols, SQL: sqlText}
	for rows.Next() {
		if out.RowCount >= opt.MaxRows {
			out.Truncated = true
			break
		}
		holders := make([]interface{}, len(cols))
		ptrs := make([]interface{}, len(cols))
		for i := range holders {
			ptrs[i] = &holders[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return QueryResult{}, fmt.Errorf("tabular: 读取结果行失败: %w", err)
		}
		row := make([]interface{}, len(cols))
		for i, h := range holders {
			row[i] = normalizeCell(h)
		}
		out.Rows = append(out.Rows, row)
		out.RowCount++
	}
	if err := rows.Err(); err != nil {
		return QueryResult{}, wrapQueryErr(qctx, err, opt.Timeout)
	}

	out.ElapsedMs = time.Since(started).Milliseconds()
	return out, nil
}

// wrapQueryErr 把超时与取消错误转成可读信息。
// 模型看到"查询超时"会知道要收敛范围，看到底层错误串则往往原地重试。
func wrapQueryErr(ctx context.Context, err error, timeout time.Duration) error {
	if ctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("tabular: 查询超时（上限 %s），请缩小统计范围或加筛选条件", timeout)
	}
	if ctx.Err() == context.Canceled {
		return fmt.Errorf("tabular: 查询已取消")
	}
	return fmt.Errorf("tabular: 查询失败: %w", err)
}

// normalizeCell 把驱动返回值转成可序列化类型。
//
// 有一类值必须显式处理：DuckDB 对 BIGINT 求 sum 会返回 HUGEINT，
// 驱动给出的是 *big.Int，既不能直接 JSON 序列化，也不是 float64。
// 不处理的话，最常用的 "SELECT sum(x)" 会得到一个无法核验的对象。
func normalizeCell(v interface{}) interface{} {
	switch x := v.(type) {
	case []byte:
		return string(x)
	case time.Time:
		return x.Format("2006-01-02 15:04:05")
	case *big.Int:
		if x == nil {
			return nil
		}
		// 能用 int64 精确表示时保留整数，避免把户数、人数这类计数变成浮点。
		if x.IsInt64() {
			return x.Int64()
		}
		f, _ := new(big.Float).SetInt(x).Float64()
		return f
	default:
		return v
	}
}

// —— 只读校验 ——

// deniedKeywords 是禁止出现在查询中的关键字。
//
// 采用黑名单而非白名单函数集：允许的 DuckDB 函数太多，白名单会频繁误伤；
// 而写操作与外部访问的关键字是封闭集合，黑名单更稳。真正的兜底是连接级的
// enable_external_access=false，本校验只是让错误更早、更可读地暴露。
var deniedKeywords = map[string]struct{}{
	"INSERT": {}, "UPDATE": {}, "DELETE": {}, "MERGE": {}, "REPLACE": {},
	"DROP": {}, "CREATE": {}, "ALTER": {}, "TRUNCATE": {},
	"ATTACH": {}, "DETACH": {}, "COPY": {}, "EXPORT": {}, "IMPORT": {},
	"INSTALL": {}, "LOAD": {}, "PRAGMA": {}, "SET": {}, "CALL": {},
	"VACUUM": {}, "CHECKPOINT": {},
	"BEGIN": {}, "COMMIT": {}, "ROLLBACK": {},
	"GRANT": {}, "REVOKE": {}, "USE": {},
}

// validateReadOnly 校验语句是单条只读查询。
func validateReadOnly(sqlText string) error {
	cleaned := stripSQLNoise(sqlText)
	if strings.TrimSpace(cleaned) == "" {
		return fmt.Errorf("tabular: SQL 为空")
	}
	if err := ensureSingleStatement(cleaned); err != nil {
		return err
	}

	tokens := tokenizeWords(cleaned)
	if len(tokens) == 0 {
		return fmt.Errorf("tabular: SQL 中没有可识别的语句")
	}
	switch strings.ToUpper(tokens[0]) {
	case "SELECT", "WITH":
	default:
		return fmt.Errorf("tabular: 只允许只读查询（SELECT / WITH），当前语句以 %q 开头", tokens[0])
	}

	for _, tk := range tokens {
		up := strings.ToUpper(tk)
		if _, bad := deniedKeywords[up]; bad {
			return fmt.Errorf("tabular: 只允许只读查询，语句中包含被禁止的关键字 %s", up)
		}
	}
	return nil
}

// ensureSingleStatement 拒绝多语句。分号只允许出现在末尾。
func ensureSingleStatement(cleaned string) error {
	idx := strings.Index(cleaned, ";")
	if idx < 0 {
		return nil
	}
	if strings.TrimSpace(cleaned[idx+1:]) != "" {
		return fmt.Errorf("tabular: 只允许执行单条查询，语句中包含多余的语句分隔")
	}
	return nil
}

// stripSQLNoise 去掉注释与字符串/标识符字面量，只保留结构。
//
// 必须按词法扫描而不是简单正则替换：'drop table t' 这种字符串里的关键字
// 不能触发拦截，而 "a;b" 这种出现在标识符里的分号也不能算语句分隔。
func stripSQLNoise(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	runes := []rune(s)

	for i := 0; i < len(runes); i++ {
		r := runes[i]
		switch {
		case r == '\'' || r == '"':
			quote := r
			b.WriteRune(' ')
			i++
			for i < len(runes) {
				if runes[i] == quote {
					// 连续两个引号是转义，继续留在字面量内
					if i+1 < len(runes) && runes[i+1] == quote {
						i += 2
						continue
					}
					break
				}
				i++
			}
		case r == '-' && i+1 < len(runes) && runes[i+1] == '-':
			for i < len(runes) && runes[i] != '\n' {
				i++
			}
			b.WriteRune('\n')
		case r == '/' && i+1 < len(runes) && runes[i+1] == '*':
			i += 2
			for i+1 < len(runes) && !(runes[i] == '*' && runes[i+1] == '/') {
				i++
			}
			i++
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// tokenizeWords 切出单词，保留下划线与数字，使 insert_time 不会被误判为 insert。
func tokenizeWords(s string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' {
			cur.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	return out
}
