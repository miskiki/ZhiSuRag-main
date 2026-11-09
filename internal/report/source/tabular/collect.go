package tabular

import (
	"context"
	"fmt"
	"math/big"

	"github.com/Tencent/WeKnora/internal/report/source"
)

// Collector 把表格查询结果转成台账证据。
//
// 为什么一条 SQL 只产出一条证据而不是每个单元格一条：一张 10×3 的结果表
// 就是 30 条证据，会直接撞上契约里"单条断言最多 20 条证据"的上限，且核验时
// 逐格比对与整表比对的计算量相同。因此表格证据携带完整结果集，由核验器按
// 单元格在其中查找。
type Collector struct {
	store *Store
}

// NewCollector 构造表格车道取数器。
func NewCollector(store *Store) *Collector {
	return &Collector{store: store}
}

// Collect 执行查询并返回结果与对应证据。
//
// queryID 需要在一次报告内唯一。它不只是编号：核验失败时靠它把正文里的
// 数字回溯到具体哪一条 SQL，是排查"这个数从哪来"的唯一线索。
func (c *Collector) Collect(
	ctx context.Context,
	ref Ref,
	queryID string,
	sqlText string,
	opt QueryOptions,
) (QueryResult, source.Evidence, error) {
	if queryID == "" {
		return QueryResult{}, source.Evidence{}, fmt.Errorf("tabular: 缺少查询编号")
	}

	res, err := c.store.Query(ctx, ref, sqlText, opt)
	if err != nil {
		return QueryResult{}, source.Evidence{}, err
	}

	ev := source.Evidence{
		Kind:          source.EvidenceSQL,
		QueryID:       queryID,
		SQL:           sqlText,
		Source:        ref.KnowledgeID,
		ResultColumns: res.Columns,
		ResultRows:    res.Rows,
	}
	// 单行单列的结果（最常见的聚合场景）额外给出标量值，
	// 供指标绑定与数字对账直接使用，免去每处都去翻结果集。
	if len(res.Rows) == 1 && len(res.Columns) == 1 {
		if v, ok := toFloat(res.Rows[0][0]); ok {
			ev.Value = &v
			ev.Column = res.Columns[0]
		}
	}

	if err := ev.Validate(); err != nil {
		return QueryResult{}, source.Evidence{}, err
	}
	return res, ev, nil
}

// ScalarByColumn 把单行结果按列名摊平成标量集合，便于按指标名取值。
// 多行结果返回错误——多行意味着需要聚合，调用方应把聚合写进 SQL。
func ScalarByColumn(res QueryResult) (map[string]float64, error) {
	if len(res.Rows) != 1 {
		return nil, fmt.Errorf("tabular: 结果有 %d 行，无法按列取标量（请在 SQL 中完成聚合）", len(res.Rows))
	}
	out := make(map[string]float64, len(res.Columns))
	for i, col := range res.Columns {
		if v, ok := toFloat(res.Rows[0][i]); ok {
			out[col] = v
		}
	}
	return out, nil
}

// ToFloat 把驱动返回值转成 float64。
//
// 导出是因为上层取数需要从结果集里取值：HUGEINT 会以 *big.Int 形式返回，
// 不转换的话既不能参与计算也不能序列化。
func ToFloat(v interface{}) (float64, bool) { return toFloat(v) }

// toFloat 把驱动返回的数值转成 float64。非数值返回 false。
func toFloat(v interface{}) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int32:
		return float64(x), true
	case int64:
		return float64(x), true
	case uint64:
		return float64(x), true
	case float32:
		return float64(x), true
	case float64:
		return x, true
	case *big.Int:
		// 驱动的 HUGEINT 返回值。normalizeCell 通常已把它转成 int64/float64，
		// 这里兜底处理未经归一化的路径。
		if x == nil {
			return 0, false
		}
		if x.IsInt64() {
			return float64(x.Int64()), true
		}
		f, _ := new(big.Float).SetInt(x).Float64()
		return f, true
	default:
		return 0, false
	}
}
