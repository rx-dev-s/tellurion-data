package store

// 内置 connector 读面（`BuiltinReadSpecs`）的守卫。
//
// 钉住两件事：
//  1. `index_daily` 的读面形状与 `market.index_daily` 的物理列一致（逐列点名，
//     区间列 `trade_date`、PIT 锚点 `as_of`、排序键 `(code, trade_date)`）；
//  2. 它确实**能被装配**（`NewDeclaredReader` 接受），且 SQL 真的打到
//     `market.index_daily`、PIT 真的按 `as_of` 过滤——不是只做声明不做读。

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tellurion-data/internal/schema"
)

func TestBuiltinReadSpecs_IndexDailyMatchesTableShape(t *testing.T) {
	specs := BuiltinReadSpecs()
	require.Len(t, specs, 1)
	spec := specs[0]

	assert.Equal(t, "index_daily", spec.DataType)
	assert.Equal(t, "index_daily", spec.Table)
	assert.Equal(t, "trade_date", spec.TimeColumn)
	assert.Equal(t, "as_of", spec.VisibleColumn, "B 集：可见锚点是现成的 as_of 列")
	assert.Equal(t, []string{"code", "trade_date"}, spec.KeyColumns,
		"排序键必须与 UNIQUE (code, trade_date) 同序，同输入才同顺序")
	assert.Equal(t, []string{
		"code", "trade_date", "open", "high", "low", "close", "pre_close",
		"change", "pct_chg", "volume", "turnover", "source", "as_of",
	}, spec.Columns, "列集 = core Migration 057 的可读列（不暴露 id）")

	// 与 schema 归属同源：表在本仓 TableNames 里，且分类是 B 集（as_of 锚点）。
	assert.Contains(t, schema.TableNames(), "market."+spec.Table)
	class, ok := schema.GateClassFor(spec.Table)
	require.True(t, ok, "index_daily 必须可分类")
	assert.Equal(t, schema.GateClassB, class, "index_daily 是 B 集（as_of 锚点、无 visible_at）")
}

// sequenceQuerier 按调用顺序回放不同的行集（读面先 COUNT 后 SELECT，两次查询）。
type sequenceQuerier struct {
	sets [][][]any
	sqls []string
	args [][]any
	n    int
}

func (q *sequenceQuerier) Query(_ context.Context, sql string, args ...any) (Rows, error) {
	q.sqls = append(q.sqls, sql)
	q.args = append(q.args, args)
	if q.n >= len(q.sets) {
		return &fakeRows{}, nil
	}
	rows := q.sets[q.n]
	q.n++
	return &fakeRows{data: rows}, nil
}

func TestDeclaredReader_ReadsIndexDailyThroughBuiltinSpec(t *testing.T) {
	tradeDate := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	asOf := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	q := &sequenceQuerier{sets: [][][]any{
		{{2}}, // COUNT(*) 被 PIT 挡下的行
		{{
			"000300.SH", tradeDate, 4010.1, 4020.2, 3980.3, 3989.7512, 4016.9479,
			-27.1967, -0.677, 22779754100.0, 469911555007.8, "tushare", asOf,
		}},
	}}
	st := newStore(t, q)

	reader, err := NewDeclaredReader(st, BuiltinReadSpecs())
	require.NoError(t, err)
	assert.Equal(t, []string{"index_daily"}, reader.DeclaredDataTypes())

	got, err := reader.ReadDeclared(context.Background(), "index_daily",
		time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC), asOf)
	require.NoError(t, err)

	require.Len(t, q.sqls, 2)
	countSQL, rowsSQL := q.sqls[0], q.sqls[1]
	assert.Contains(t, countSQL, "market.index_daily")
	assert.Contains(t, countSQL, `"as_of" > $3`, "被挡下的行按 PIT 锚点计数")
	assert.Contains(t, rowsSQL, "SELECT")
	assert.Contains(t, rowsSQL, "market.index_daily")
	assert.Contains(t, rowsSQL, `"trade_date" >= $1`)
	assert.Contains(t, rowsSQL, `"trade_date" <= $2`)
	assert.Contains(t, rowsSQL, `"as_of" <= $3`, "PIT 只认 as_of 锚点")
	assert.Contains(t, rowsSQL, `ORDER BY "code", "trade_date"`)
	assert.NotContains(t, rowsSQL, "SELECT *", "列集必须逐列点名")

	assert.Equal(t, 2, got.Dropped)
	require.Len(t, got.Rows, 1)
	row := got.Rows[0]
	assert.Equal(t, "000300.SH", row["code"])
	assert.Equal(t, tradeDate, row["trade_date"])
	assert.Equal(t, 3989.7512, row["close"])
	assert.Equal(t, 469911555007.8, row["turnover"])
	assert.Equal(t, asOf, row["as_of"])
	assert.True(t, strings.EqualFold("index_daily", got.DataType))
}
