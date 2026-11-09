package tabular

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	_ "github.com/duckdb/duckdb-go/v2"
)

// Ref 标识一份知识文件。库文件按租户隔离，避免跨租户读到彼此的表。
type Ref struct {
	TenantID    uint64
	KnowledgeID string
}

// key 是库文件路径与锁的键。
func (r Ref) key() string {
	return fmt.Sprintf("%d:%s", r.TenantID, r.KnowledgeID)
}

var unsafeIdent = regexp.MustCompile(`[^a-zA-Z0-9_]`)

// tableName 由 knowledge id 推导表名。
//
// 与既有 data_analysis 工具保持同样的命名习惯（k_<id>），便于排查时对照；
// 但两者位于不同数据库文件，不存在命名冲突。
func (r Ref) tableName() string {
	return "k_" + unsafeIdent.ReplaceAllString(r.KnowledgeID, "_")
}

// DefaultMaxOpen 是同时打开的库文件数量上限。每份文件对应一个独立 DuckDB
// 实例，开太多会吃内存（DuckDB 默认按机器核数分配线程与缓存）。
const DefaultMaxOpen = 8

// Options 是 Store 的可选项。
type Options struct {
	// MaxOpen 是同时打开的库文件数量上限，<=0 时取 DefaultMaxOpen。
	MaxOpen int
}

// TableInfo 描述一张已物化的表。
type TableInfo struct {
	Table        string   `json:"table"`
	Sheet        string   `json:"sheet,omitempty"`
	Rows         int64    `json:"rows"`
	Columns      []Column `json:"columns"`
	TotalRegions []string `json:"total_regions,omitempty"`
}

// Result 是一次 Ensure 的结果。
type Result struct {
	// Tables 是本次可用的全部表，CSV 一份、多工作表 Excel 多份。
	Tables []TableInfo
	// Rebuilt 表示本次是否重建（false 说明命中了指纹缓存）。
	Rebuilt bool
	// ElapsedMs 是本次 Ensure 的耗时，用于观测首查与复用的差距。
	ElapsedMs int64
}

// Store 管理报告模块自己的 DuckDB 库文件。
//
// 刻意不复用进程中既有的 :memory: 实例：那个实例是全局单例，表名由 knowledge
// id 推导，多个会话并发建表会互相干扰。这里的每份文件独立成库，天然隔离。
type Store struct {
	root    string
	maxOpen int

	mu    sync.Mutex // 保护 open 与 lru
	open  map[string]*sql.DB
	lru   []string // 最近使用在末尾
	lockM sync.Mutex
	locks map[string]*sync.Mutex // 每份库文件一把锁，避免并发重建
}

// NewStore 创建库文件存储。root 是库文件根目录，不存在时自动创建。
func NewStore(root string, opt Options) (*Store, error) {
	if root == "" {
		return nil, fmt.Errorf("tabular: 库文件根目录不能为空")
	}
	if err := os.MkdirAll(root, 0o750); err != nil {
		return nil, fmt.Errorf("tabular: 创建库文件目录失败: %w", err)
	}
	maxOpen := opt.MaxOpen
	if maxOpen <= 0 {
		maxOpen = DefaultMaxOpen
	}
	return &Store{
		root:    root,
		maxOpen: maxOpen,
		open:    make(map[string]*sql.DB),
		locks:   make(map[string]*sync.Mutex),
	}, nil
}

// dbPath 返回某租户某知识文件对应的库文件路径。
func (s *Store) dbPath(ref Ref) string {
	return filepath.Join(s.root, fmt.Sprintf("t%d", ref.TenantID), ref.tableName()+".duckdb")
}

// Ensure 保证库里存在该文件对应的表，必要时重建。
//
// 重建判定只看原始文件的指纹。指纹相同即认为数据未变，直接复用已有表，
// 不再解析文件——这是"第二次访问要快"的实现方式。
func (s *Store) Ensure(ctx context.Context, ref Ref, src Source) (Result, error) {
	started := time.Now()

	path := s.dbPath(ref)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return Result{}, fmt.Errorf("tabular: 创建租户目录失败: %w", err)
	}

	lk := s.lockFor(path)
	lk.Lock()
	defer lk.Unlock()

	db, err := s.acquire(path)
	if err != nil {
		return Result{}, err
	}

	res, err := s.ensureLocked(ctx, db, ref, src)
	if err != nil {
		return Result{}, err
	}
	res.ElapsedMs = time.Since(started).Milliseconds()
	return res, nil
}

func (s *Store) ensureLocked(ctx context.Context, db *sql.DB, ref Ref, src Source) (Result, error) {
	if err := ensureMeta(ctx, db); err != nil {
		return Result{}, err
	}

	cached, err := readMeta(ctx, db, ref.key())
	if err != nil {
		return Result{}, err
	}
	fingerprint := src.SHA256
	if src.PreserveTotals {
		fingerprint += ":preserve-totals"
	}
	if cached != nil && cached.SHA256 == fingerprint && len(cached.Tables) > 0 {
		return Result{Tables: cached.Tables, Rebuilt: false}, nil
	}

	// 需要重建：先解析文件，再删旧表建新表。
	sheets, err := loadSheets(src)
	if err != nil {
		return Result{}, err
	}
	if len(sheets) == 0 {
		return Result{}, fmt.Errorf("tabular: 文件 %s 中未发现可用的数据表", src.DisplayName)
	}

	if cached != nil {
		for _, t := range cached.Tables {
			if _, err := db.ExecContext(ctx, fmt.Sprintf(`DROP TABLE IF EXISTS %s`, quoteIdent(t.Table))); err != nil {
				return Result{}, fmt.Errorf("tabular: 删除旧表 %s 失败: %w", t.Table, err)
			}
		}
	}

	tables := make([]TableInfo, 0, len(sheets))
	used := make(map[string]bool, len(sheets))
	for i, sh := range sheets {
		name := tableNameForSheet(ref, sh.Name, i, len(sheets), used)
		info, err := createTable(ctx, db, name, sh)
		if err != nil {
			return Result{}, err
		}
		if src.PreserveTotals {
			info.TotalRegions = sourceTotalRegions(sh)
		}
		tables = append(tables, info)
	}

	if err := writeMeta(ctx, db, ref.key(), fingerprint, tables); err != nil {
		return Result{}, err
	}
	return Result{Tables: tables, Rebuilt: true}, nil
}

// tableNameForSheet 生成工作表对应的表名。
//
// 中文工作表名经过标识符清理后往往变成空串（"脱贫人口" → 全下划线），
// 多张表会因此撞名。清理后无有效字符时退回 s<序号>，并保证同库内唯一。
func tableNameForSheet(ref Ref, sheetName string, idx, total int, used map[string]bool) string {
	if total == 1 {
		used[ref.tableName()] = true
		return ref.tableName()
	}
	slug := strings.Trim(unsafeIdent.ReplaceAllString(sheetName, "_"), "_")
	if slug == "" {
		slug = fmt.Sprintf("s%d", idx+1)
	}
	name := ref.tableName() + "__" + slug
	for i := 2; used[name]; i++ {
		name = fmt.Sprintf("%s__%s_%d", ref.tableName(), slug, i)
	}
	used[name] = true
	return name
}

// acquire 取出库文件连接，必要时按 LRU 淘汰。
func (s *Store) acquire(path string) (*sql.DB, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if db, ok := s.open[path]; ok {
		s.touchLocked(path)
		return db, nil
	}

	db, err := sql.Open("duckdb", path)
	if err != nil {
		return nil, fmt.Errorf("tabular: 打开库文件失败: %w", err)
	}
	// DuckDB 的文件库在同一时刻只允许一个写连接。限制为单连接可以避免
	// database/sql 池并发开连接时报 "database is locked"，代价是同一份表的
	// 并发查询会串行——报告场景下每个文件都是顺序取数，可以接受。
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	if err := db.PingContext(context.Background()); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("tabular: 连接库文件失败: %w", err)
	}

	// 关闭外部访问。DuckDB 默认允许 read_csv / COPY / ATTACH 触及宿主文件系统，
	// 而查询语句由模型生成，等于把任意文件读取能力交给模型。这一层是语句校验
	// 拦不住的那部分（read_csv 本身是合法的 SELECT 函数调用）。
	// 设置失败时直接报错而不是继续：宁可不可用，也不能带着敞开的文件访问运行。
	if _, err := db.ExecContext(context.Background(), "SET enable_external_access=false"); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("tabular: 关闭外部文件访问失败，拒绝继续: %w", err)
	}

	s.open[path] = db
	s.lru = append(s.lru, path)
	s.evictLocked()
	return db, nil
}

func (s *Store) touchLocked(path string) {
	for i, p := range s.lru {
		if p == path {
			s.lru = append(s.lru[:i], s.lru[i+1:]...)
			break
		}
	}
	s.lru = append(s.lru, path)
}

func (s *Store) evictLocked() {
	for len(s.lru) > s.maxOpen {
		oldest := s.lru[0]
		s.lru = s.lru[1:]
		if db, ok := s.open[oldest]; ok {
			_ = db.Close()
			delete(s.open, oldest)
		}
	}
}

func (s *Store) lockFor(path string) *sync.Mutex {
	s.lockM.Lock()
	defer s.lockM.Unlock()
	if lk, ok := s.locks[path]; ok {
		return lk
	}
	lk := &sync.Mutex{}
	s.locks[path] = lk
	return lk
}

// OpenCount 返回当前打开的库文件数量，供观测与测试使用。
func (s *Store) OpenCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.open)
}

// Close 关闭全部库文件连接。调用后 Store 不可再用。
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var firstErr error
	for path, db := range s.open {
		if err := db.Close(); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("tabular: 关闭 %s 失败: %w", path, err)
		}
		delete(s.open, path)
	}
	s.lru = nil
	return firstErr
}

// quoteIdent 给标识符加双引号并转义内部双引号，防止列名中的特殊字符破坏 SQL。
func quoteIdent(s string) string {
	out := make([]rune, 0, len(s)+2)
	out = append(out, '"')
	for _, r := range s {
		if r == '"' {
			out = append(out, '"')
		}
		out = append(out, r)
	}
	out = append(out, '"')
	return string(out)
}

// —— 元信息 ——

const metaDDL = `CREATE TABLE IF NOT EXISTS _report_meta (
	ref_key    VARCHAR PRIMARY KEY,
	source_sha VARCHAR NOT NULL,
	tables     VARCHAR NOT NULL,
	updated_at TIMESTAMP NOT NULL
)`

type metaRow struct {
	SHA256 string
	Tables []TableInfo
}

func ensureMeta(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, metaDDL); err != nil {
		return fmt.Errorf("tabular: 初始化元信息表失败: %w", err)
	}
	return nil
}

func readMeta(ctx context.Context, db *sql.DB, key string) (*metaRow, error) {
	var sha, tablesJSON string
	err := db.QueryRowContext(ctx,
		`SELECT source_sha, tables FROM _report_meta WHERE ref_key = ?`, key).Scan(&sha, &tablesJSON)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("tabular: 读取元信息失败: %w", err)
	}
	var tables []TableInfo
	if err := json.Unmarshal([]byte(tablesJSON), &tables); err != nil {
		// 元信息损坏不应让整份文件不可用，按未缓存处理，触发重建。
		return nil, nil
	}
	return &metaRow{SHA256: sha, Tables: tables}, nil
}

func writeMeta(ctx context.Context, db *sql.DB, key, sha string, tables []TableInfo) error {
	payload, err := json.Marshal(tables)
	if err != nil {
		return fmt.Errorf("tabular: 序列化元信息失败: %w", err)
	}
	_, err = db.ExecContext(ctx,
		`INSERT INTO _report_meta (ref_key, source_sha, tables, updated_at) VALUES (?, ?, ?, ?)
		 ON CONFLICT (ref_key) DO UPDATE SET source_sha = EXCLUDED.source_sha,
		     tables = EXCLUDED.tables, updated_at = EXCLUDED.updated_at`,
		key, sha, string(payload), time.Now())
	if err != nil {
		return fmt.Errorf("tabular: 写入元信息失败: %w", err)
	}
	return nil
}
