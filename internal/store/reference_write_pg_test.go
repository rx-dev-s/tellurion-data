package store_test

// PG 腿：只在 DATABASE_URL 存在时跑（CI 不设 ⇒ skip）。复用 write_pg_test.go
// 的临时 schema 隔离，验证 `ReferenceWriter` 的 ON CONFLICT 语义真的能跑：
//   - 同 symbol 二次 upsert 覆盖可变列（name/status）；
//   - 源端没给的字段（industry 空 / market_cap nil）不擦掉已有值；
//   - 日历按 trade_date 覆盖 is_trading_day。
//
// 为什么需要这条：单测只钉了参数形状，SQL 本身（别名、COALESCE、ON CONFLICT
// 列是否存在）只有真库能证明。

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/ruoxizhnya/tellurion-contracts/domain/market"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tellurion-data/internal/ingest"
	"tellurion-data/internal/store"
)

// weightOf 造一个「源端明确披露」的权重（ADR-0015 三态：nil = 未披露）。
func weightOf(v float64) *float64 { return &v }

func TestReferenceWriter_PG_UpsertStocksOverwritesAndPreservesUnknowns(t *testing.T) {
	pool := pgPool(t)
	scratch := scratchSchema(t, pool)
	writer, err := store.NewReferenceWriter(store.PoolWriteDB(pool), store.Options{MarketSchema: scratch})
	require.NoError(t, err)
	ctx := context.Background()

	listDate := time.Date(1991, 4, 3, 0, 0, 0, 0, time.UTC)
	delistDate := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	written, err := writer.UpsertStocks(ctx, []market.Stock{{
		Symbol: "000001.SZ", Name: "平安银行", Exchange: "SZSE",
		Industry: "银行", ListDate: listDate, DelistDate: &delistDate, Status: "active",
	}})
	require.NoError(t, err)
	assert.Equal(t, 1, written)

	// 第二轮：名称与状态变、源端没给 industry / market_cap / delist_date。
	written, err = writer.UpsertStocks(ctx, []market.Stock{{
		Symbol: "000001.SZ", Name: "平安银行(新)", Exchange: "SZSE", Status: "delisted",
	}})
	require.NoError(t, err)
	assert.Equal(t, 1, written)

	var name, industry, status string
	var marketCap *float64
	var storedDelist *time.Time
	err = pool.QueryRow(ctx,
		"SELECT name, industry, status, market_cap, delist_date FROM "+scratch+".stocks WHERE symbol = $1",
		"000001.SZ").Scan(&name, &industry, &status, &marketCap, &storedDelist)
	require.NoError(t, err)
	assert.Equal(t, "平安银行(新)", name, "name must be overwritten")
	assert.Equal(t, "银行", industry, "missing industry must not erase the stored value")
	assert.Equal(t, "delisted", status, "status must be overwritten")
	assert.Nil(t, marketCap, "nil market_cap must stay SQL NULL（不得写成 0）")
	require.NotNil(t, storedDelist, "delist_date must be persisted")
	assert.Equal(t, "2020-01-01", storedDelist.Format("2006-01-02"),
		"missing delist_date must not erase the stored value")
}

// 指数日线（2026-12-13 从 core 迁入）：同 (code, trade_date) 二次 upsert 覆盖
// 必填列、不擦掉源端本轮没给的列（open/turnover），且不产生重复行。
//
// 为什么需要真库腿：`ON CONFLICT (code, trade_date)` 依赖 core Migration 057 的
// 唯一约束真实存在、`COALESCE(EXCLUDED.x, d.x)` 的别名写法合法——单测只钉
// 参数形状，SQL 只有真库能证明。
func TestReferenceWriter_PG_UpsertIndexDailyIsIdempotentAndPreservesUnknowns(t *testing.T) {
	pool := pgPool(t)
	scratch := scratchSchema(t, pool)
	writer, err := store.NewReferenceWriter(store.PoolWriteDB(pool), store.Options{MarketSchema: scratch})
	require.NoError(t, err)
	ctx := context.Background()

	tradeDate := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	firstAsOf := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	open := 4010.1
	turnover := 469911555007.8
	written, err := writer.UpsertIndexDaily(ctx, []store.IndexDaily{{
		Code:      "000300.SH",
		TradeDate: tradeDate,
		Open:      &open,
		Close:     3989.7512,
		Volume:    22779754100,
		Turnover:  &turnover,
		Source:    "tushare",
		AsOf:      firstAsOf,
	}})
	require.NoError(t, err)
	assert.Equal(t, 1, written)

	// 第二轮：close / volume 变了；open / turnover 源端本轮没给。
	secondAsOf := firstAsOf.Add(2 * time.Hour)
	written, err = writer.UpsertIndexDaily(ctx, []store.IndexDaily{{
		Code:      "000300.SH",
		TradeDate: tradeDate,
		Close:     3990.1234,
		Volume:    22800000000,
		Source:    "tushare",
		AsOf:      secondAsOf,
	}})
	require.NoError(t, err)
	assert.Equal(t, 1, written)

	var closeV, volumeV float64
	var storedOpen, storedTurnover *float64
	var stampedAt time.Time
	err = pool.QueryRow(ctx,
		"SELECT close, volume, open, turnover, as_of FROM "+scratch+
			".index_daily WHERE code = $1 AND trade_date = $2",
		"000300.SH", tradeDate).Scan(&closeV, &volumeV, &storedOpen, &storedTurnover, &stampedAt)
	require.NoError(t, err)
	assert.Equal(t, 3990.1234, closeV, "close 必须被覆盖（NOT NULL 列）")
	assert.Equal(t, 22800000000.0, volumeV, "volume 必须被覆盖（NOT NULL 列）")
	require.NotNil(t, storedOpen, "源端本轮没给 open，不许擦掉上一轮的值")
	assert.Equal(t, 4010.1, *storedOpen)
	require.NotNil(t, storedTurnover, "源端本轮没给 turnover，不许擦掉上一轮的值")
	assert.InDelta(t, 469911555007.8, *storedTurnover, 1e-3)
	assert.True(t, stampedAt.Equal(secondAsOf), "as_of 反映最近一次写入")

	var count int
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT count(*) FROM "+scratch+".index_daily WHERE code = $1", "000300.SH").Scan(&count))
	assert.Equal(t, 1, count, "upsert 不得产生重复行")

	// 拒写：主键缺失 / 非有限值都必须响亮失败，且不落半行。
	_, err = writer.UpsertIndexDaily(ctx, []store.IndexDaily{{TradeDate: tradeDate, Close: 1, Volume: 1, AsOf: secondAsOf}})
	require.Error(t, err, "empty code must be rejected")
	nan := math.NaN()
	_, err = writer.UpsertIndexDaily(ctx, []store.IndexDaily{{
		Code: "000300.SH", TradeDate: tradeDate, Close: nan, Volume: 1, AsOf: secondAsOf,
	}})
	require.Error(t, err, "non-finite close must be rejected")
}

func TestReferenceWriter_PG_UpsertTradingDaysOverwritesOpenFlag(t *testing.T) {
	pool := pgPool(t)
	scratch := scratchSchema(t, pool)
	writer, err := store.NewReferenceWriter(store.PoolWriteDB(pool), store.Options{MarketSchema: scratch})
	require.NoError(t, err)
	ctx := context.Background()

	day := time.Date(2026, 11, 9, 0, 0, 0, 0, time.UTC)
	_, err = writer.UpsertTradingDays(ctx, []store.TradingDay{{Date: day, Exchange: "SSE", IsTradingDay: false}})
	require.NoError(t, err)
	_, err = writer.UpsertTradingDays(ctx, []store.TradingDay{{Date: day, Exchange: "SSE", IsTradingDay: true}})
	require.NoError(t, err)

	var open bool
	var exchange string
	err = pool.QueryRow(ctx,
		"SELECT exchange, is_trading_day FROM "+scratch+".trading_calendar WHERE trade_date = $1",
		day).Scan(&exchange, &open)
	require.NoError(t, err)
	assert.Equal(t, "SSE", exchange)
	assert.True(t, open, "second upsert must overwrite is_trading_day")

	var count int
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT count(*) FROM "+scratch+".trading_calendar WHERE trade_date = $1", day).Scan(&count))
	assert.Equal(t, 1, count, "upsert must not duplicate the row")
}

// 历史区间整段替换的真库腿：区间行（含 out_date）真的落库、重跑幂等、
// 且只清这一个指数（另一个指数的行不受影响）。
func TestReferenceWriter_PG_ReplaceIndexConstituentHistoryIsIdempotentPerIndex(t *testing.T) {
	pool := pgPool(t)
	scratch := scratchSchema(t, pool)
	writer, err := store.NewReferenceWriter(store.PoolWriteDB(pool), store.Options{MarketSchema: scratch})
	require.NoError(t, err)
	ctx := context.Background()

	_, err = pool.Exec(ctx, "INSERT INTO "+scratch+
		`.index_constituents (index_code, symbol, in_date, out_date, weight)
		 VALUES ('000905.SH', '600000.SH', '2020-01-01', NULL, 1.0)`)
	require.NoError(t, err)

	start := time.Date(2021, 1, 29, 0, 0, 0, 0, time.UTC)
	end := time.Date(2021, 7, 30, 0, 0, 0, 0, time.UTC)
	rows := []ingest.ConstituentInterval{
		{IndexCode: "000300.SH", Symbol: "600519.SH", InDate: start, Weight: weightOf(3.1)},
		{IndexCode: "000300.SH", Symbol: "000001.SZ", InDate: start, OutDate: &end, Weight: weightOf(1.0)},
		{IndexCode: "000300.SH", Symbol: "600000.SH", InDate: end, Weight: weightOf(2.0)},
	}
	written, err := writer.ReplaceIndexConstituentHistory(ctx, "000300.SH", rows)
	require.NoError(t, err)
	assert.Equal(t, 3, written)

	// 重跑同参数：行集不翻倍（幂等）。
	written, err = writer.ReplaceIndexConstituentHistory(ctx, "000300.SH", rows)
	require.NoError(t, err)
	assert.Equal(t, 3, written)

	var total int
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT count(*) FROM "+scratch+".index_constituents WHERE index_code = '000300.SH'").Scan(&total))
	assert.Equal(t, 3, total, "rerun must replace, not append")

	// 期末时点：600519.SH（开放）+ 600000.SH（7-30 进入）；000001.SZ 已在 7-30 调出。
	var atEnd int
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT count(*) FROM "+scratch+`.index_constituents
		 WHERE index_code = '000300.SH' AND in_date <= '2021-07-30'
		   AND (out_date IS NULL OR out_date > '2021-07-30')`).Scan(&atEnd))
	assert.Equal(t, 2, atEnd)

	// 另一个指数不受整段替换影响。
	var other int
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT count(*) FROM "+scratch+".index_constituents WHERE index_code = '000905.SH'").Scan(&other))
	assert.Equal(t, 1, other)
}

// 增量推进的真库腿：新增插入、调出补 out_date、存量更新权重；同期重放幂等。
func TestReferenceWriter_PG_AdvanceIndexConstituentsDerivesIntervals(t *testing.T) {
	pool := pgPool(t)
	scratch := scratchSchema(t, pool)
	writer, err := store.NewReferenceWriter(store.PoolWriteDB(pool), store.Options{MarketSchema: scratch})
	require.NoError(t, err)
	ctx := context.Background()

	snap1 := time.Date(2026, 9, 30, 0, 0, 0, 0, time.UTC)
	snap2 := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	_, err = writer.AdvanceIndexConstituents(ctx, "000300.SH", snap1, []ingest.IndexWeightRow{
		{Symbol: "600519.SH", Weight: weightOf(3.1)},
		{Symbol: "000001.SZ", Weight: weightOf(1.0)},
	})
	require.NoError(t, err)

	// 第二期：000001.SZ 调出，600519.SH 权重变，600000.SH 新进。
	_, err = writer.AdvanceIndexConstituents(ctx, "000300.SH", snap2, []ingest.IndexWeightRow{
		{Symbol: "600519.SH", Weight: weightOf(3.2)},
		{Symbol: "600000.SH", Weight: weightOf(2.0)},
	})
	require.NoError(t, err)

	var openCount int
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT count(*) FROM "+scratch+
			".index_constituents WHERE index_code = '000300.SH' AND out_date IS NULL").Scan(&openCount))
	assert.Equal(t, 2, openCount, "second snapshot leaves exactly two open rows")

	var outDate time.Time
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT out_date FROM "+scratch+
			".index_constituents WHERE index_code = '000300.SH' AND symbol = '000001.SZ'").Scan(&outDate))
	assert.Equal(t, "2026-10-31", outDate.Format("2006-01-02"), "removed symbol must be closed at the next snapshot")

	var weight float64
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT weight FROM "+scratch+
			".index_constituents WHERE index_code = '000300.SH' AND symbol = '600519.SH' AND out_date IS NULL").
		Scan(&weight))
	assert.InDelta(t, 3.2, weight, 1e-9, "surviving symbol keeps one open row with latest weight")

	// 同期重放：不新增行。
	_, err = writer.AdvanceIndexConstituents(ctx, "000300.SH", snap2, []ingest.IndexWeightRow{
		{Symbol: "600519.SH", Weight: weightOf(3.2)},
		{Symbol: "600000.SH", Weight: weightOf(2.0)},
	})
	require.NoError(t, err)

	var total int
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT count(*) FROM "+scratch+".index_constituents WHERE index_code = '000300.SH'").Scan(&total))
	assert.Equal(t, 3, total, "replaying the same snapshot must not append rows")
}

// 库层的结构性事实（ADR-0015）：`weight` 只允许 NULL 或正有限值，不靠写面自觉。
//
// 判据是**绕过 Go 写面、直接 SQL 插非法值**必须被库拒（SQLSTATE 23514 =
// check_violation，且约束名可定位），而 `NULL`（源端未披露）与正值必须能写。
// 非法值包含 `NaN` / `±Inf`：Postgres 的 float8 排序把 NaN 当作大于一切非 NaN 值，
// 少了谓词里的 `<> 'NaN'` 它们会静默进库。把 `ck_index_constituents_weight`
// 从 DDL / 回填里删掉或弱化，本用例立刻红。
func TestReferenceWriter_PG_DatabaseRejectsInvalidWeight(t *testing.T) {
	pool := pgPool(t)
	scratch := scratchSchema(t, pool)
	ctx := context.Background()

	// 先确认约束在位，否则下面的「必须被拒」会退化成空断言。
	var conname string
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT conname FROM pg_constraint WHERE conrelid = to_regclass($1) AND conname = $2`,
		scratch+".index_constituents", "ck_index_constituents_weight").Scan(&conname))

	insert := "INSERT INTO " + scratch + ".index_constituents (index_code, symbol, in_date, weight) VALUES ($1, $2, $3, $4)"

	_, err := pool.Exec(ctx, insert, "000300.SH", "600519.SH", "2021-01-29", nil)
	require.NoError(t, err, "weight NULL 必须合法：源端未披露是一个事实")

	_, err = pool.Exec(ctx, insert, "000300.SH", "600000.SH", "2021-01-29", 3.1)
	require.NoError(t, err, "正权重必须合法")

	for _, bad := range []float64{0, -1.5, math.NaN(), math.Inf(1), math.Inf(-1)} {
		_, err := pool.Exec(ctx, insert, "000300.SH", "000001.SZ", "2021-01-29", bad)
		require.Error(t, err, "weight=%v 必须被库拒（读面不许替它兜底）", bad)
		var pgErr *pgconn.PgError
		require.ErrorAs(t, err, &pgErr)
		assert.Equal(t, "23514", pgErr.Code, "weight=%v 必须是 check_violation，不是连接/权限错误", bad)
		assert.Equal(t, "ck_index_constituents_weight", pgErr.ConstraintName, "约束名要能定位到 ADR-0015")
	}

	var rows int
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT count(*) FROM "+scratch+".index_constituents").Scan(&rows))
	assert.Equal(t, 2, rows, "被拒的两行不许留下任何写入")
}

// 可缺失字段的真库往返（contracts v0.17.0 / AD-7、AD-11）：
//
//	写入 nil  ⇒ SQL NULL ⇒ 读回 nil（不是 0、不是零时刻）；
//	写入 &0   ⇒ SQL 0    ⇒ 读回 &0（真实 0 与「拿不到」必须可分）；
//	写入真实值 ⇒ 原值。
//
// 为什么必须真库：单测只钉了参数形状，`NULL` 与 `0` 是不是真的落成两个不同的
// 列值、`pgx` 扫描 NULL 到 `*float64` / `*time.Time` 是不是真的给 nil，只有
// Timescale 实例能证明。
func TestReferenceWriter_PG_ReferenceNullabilityRoundTrip(t *testing.T) {
	pool := pgPool(t)
	scratch := scratchSchema(t, pool)
	writer, err := store.NewReferenceWriter(store.PoolWriteDB(pool), store.Options{MarketSchema: scratch})
	require.NoError(t, err)
	reader, err := store.New(store.PoolQuerier(pool), store.Options{MarketSchema: scratch})
	require.NoError(t, err)
	ctx := context.Background()

	zeroCap := 0.0
	realCap := 1234567.89
	_, err = writer.UpsertStocks(ctx, []market.Stock{
		{Symbol: "000001.SZ", Name: "拿不到市值", Exchange: "SZSE", Status: "active"},
		{Symbol: "000002.SZ", Name: "零市值", Exchange: "SZSE", MarketCap: &zeroCap, Status: "active"},
		{Symbol: "600000.SH", Name: "有市值", Exchange: "SSE", MarketCap: &realCap, Status: "active"},
	})
	require.NoError(t, err)

	// 单只读面
	missing, found, err := reader.Stock(ctx, "000001.SZ")
	require.NoError(t, err)
	require.True(t, found)
	assert.Nil(t, missing.MarketCap, "写入 nil ⇒ 读回 nil（不得折成 0）")

	zero, found, err := reader.Stock(ctx, "000002.SZ")
	require.NoError(t, err)
	require.True(t, found)
	require.NotNil(t, zero.MarketCap, "显式 0 是一个真实观测，读回不能是 nil")
	assert.Equal(t, 0.0, *zero.MarketCap, "0 必须原样保留")

	real, found, err := reader.Stock(ctx, "600000.SH")
	require.NoError(t, err)
	require.True(t, found)
	require.NotNil(t, real.MarketCap)
	assert.InDelta(t, realCap, *real.MarketCap, 1e-9)

	// 列表读面同一口径（不许在 SELECT 里 COALESCE 成 0）
	all, err := reader.Stocks(ctx, "")
	require.NoError(t, err)
	bySymbol := make(map[string]market.Stock, len(all))
	for _, s := range all {
		bySymbol[s.Symbol] = s
	}
	assert.Nil(t, bySymbol["000001.SZ"].MarketCap, "列表读面同样不得把 NULL 折成 0")
	require.NotNil(t, bySymbol["000002.SZ"].MarketCap)
	assert.Equal(t, 0.0, *bySymbol["000002.SZ"].MarketCap)
	require.NotNil(t, bySymbol["600000.SH"].MarketCap)

	// 成分区间：nil = 仍在指数内；有值 = 调出日。
	// 权重三态（ADR-0015）：未披露 ⇒ SQL NULL ⇒ 读面编码成 0；已披露 ⇒ 原值。
	inDate := time.Date(2021, 1, 29, 0, 0, 0, 0, time.UTC)
	outDate := time.Date(2021, 7, 30, 0, 0, 0, 0, time.UTC)
	_, err = writer.ReplaceIndexConstituentHistory(ctx, "000300.SH", []ingest.ConstituentInterval{
		{IndexCode: "000300.SH", Symbol: "600519.SH", InDate: inDate},
		{IndexCode: "000300.SH", Symbol: "000001.SZ", InDate: inDate, OutDate: &outDate, Weight: weightOf(1.0)},
	})
	require.NoError(t, err)

	history, err := reader.IndexConstituentHistory(ctx, "000300.SH")
	require.NoError(t, err)
	intervals := make(map[string]market.IndexConstituent, len(history))
	for _, row := range history {
		intervals[row.Symbol] = row
	}
	assert.Nil(t, intervals["600519.SH"].OutDate, "仍在指数内 ⇒ out_date NULL ⇒ nil（不是零时刻）")
	require.NotNil(t, intervals["000001.SZ"].OutDate)
	assert.Equal(t, outDate, *intervals["000001.SZ"].OutDate)

	// 权重：未披露 ⇒ 库内 NULL ⇒ 读面 0（ADR-0015 的总编码）；已披露 ⇒ 原值。
	assert.Equal(t, 0.0, intervals["600519.SH"].Weight,
		"未披露权重必须落成 NULL 并由读面编码成 0（ADR-0015：0 是「未知」的唯一编码）")
	assert.InDelta(t, 1.0, intervals["000001.SZ"].Weight, 1e-9, "已披露权重读回原值")

	// 时点读面：仍在指数内的那一行 OutDate 仍是 nil（不折成零时刻）。
	live, err := reader.IndexConstituents(ctx, "000300.SH", inDate.AddDate(0, 1, 0))
	require.NoError(t, err)
	require.Len(t, live, 2)
	liveBySymbol := make(map[string]market.IndexConstituent, len(live))
	for _, row := range live {
		liveBySymbol[row.Symbol] = row
	}
	assert.Nil(t, liveBySymbol["600519.SH"].OutDate, "时点读面不得把 NULL 的调出日折成零时刻")
	require.NotNil(t, liveBySymbol["000001.SZ"].OutDate)
	assert.Equal(t, outDate, *liveBySymbol["000001.SZ"].OutDate)
}

// 财报的真库腿：`ann_date` 落库、生成列 `available_date` 按它取值；
// 同参数重跑内容哈希不变（幂等 upsert）；NULL 不擦掉已有值。
func TestReferenceWriter_PG_UpsertFundamentalsKeepsAnnDateAndIsIdempotent(t *testing.T) {
	pool := pgPool(t)
	scratch := scratchSchema(t, pool)
	writer, err := store.NewReferenceWriter(store.PoolWriteDB(pool), store.Options{MarketSchema: scratch})
	require.NoError(t, err)
	ctx := context.Background()

	period := time.Date(2024, 9, 30, 0, 0, 0, 0, time.UTC)
	ann := time.Date(2024, 10, 25, 0, 0, 0, 0, time.UTC)
	roe := 12.5
	row := market.Fundamental{Symbol: "600036.SH", Date: period, AnnDate: &ann, ROE: &roe}

	written, err := writer.UpsertFundamentals(ctx, []market.Fundamental{row})
	require.NoError(t, err)
	assert.Equal(t, 1, written)

	rowHash := func() string {
		var h string
		require.NoError(t, pool.QueryRow(ctx,
			"SELECT md5(row_to_json(f)::text) FROM "+scratch+".stock_fundamentals f").Scan(&h))
		return h
	}
	first := rowHash()

	// 同参数重跑：行数不增加、内容逐字节不变。
	written, err = writer.UpsertFundamentals(ctx, []market.Fundamental{row})
	require.NoError(t, err)
	assert.Equal(t, 1, written)
	assert.Equal(t, first, rowHash(), "same-parameter rerun must be byte-identical (idempotent upsert)")

	var (
		storedAnn  *time.Time
		available  time.Time
		storedPE   *float64
		storedROE  *float64
		storedDate time.Time
	)
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT trade_date, ann_date, available_date, pe, roe FROM "+scratch+
			".stock_fundamentals WHERE ts_code = '600036.SH'").Scan(
		&storedDate, &storedAnn, &available, &storedPE, &storedROE))
	assert.Equal(t, "2024-09-30", storedDate.Format("2006-01-02"))
	require.NotNil(t, storedAnn, "ann_date must be persisted")
	assert.Equal(t, "2024-10-25", storedAnn.Format("2006-01-02"))
	assert.Equal(t, "2024-10-25", available.Format("2006-01-02"),
		"available_date must follow ann_date (PIT), not the report period")
	assert.Nil(t, storedPE, "missing pe must stay NULL (nil≠0)")
	require.NotNil(t, storedROE)
	assert.InDelta(t, 12.5, *storedROE, 1e-9)

	// 第二轮：只给 roe 新值，NULL 列不许把已有的 ann_date 擦掉。
	newROE := 13.0
	_, err = writer.UpsertFundamentals(ctx, []market.Fundamental{{
		Symbol: "600036.SH", Date: period, ROE: &newROE,
	}})
	require.NoError(t, err)
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT ann_date, roe FROM "+scratch+
			".stock_fundamentals WHERE ts_code = '600036.SH'").Scan(&storedAnn, &storedROE))
	require.NotNil(t, storedAnn, "NULL ann_date must not erase the stored value")
	assert.Equal(t, "2024-10-25", storedAnn.Format("2006-01-02"))
	require.NotNil(t, storedROE)
	assert.InDelta(t, 13.0, *storedROE, 1e-9)

	// 没有 ann_date 的期：available_date 退化成报告期（生成列的兜底语义）。
	_, err = writer.UpsertFundamentals(ctx, []market.Fundamental{{
		Symbol: "600036.SH", Date: time.Date(2024, 6, 30, 0, 0, 0, 0, time.UTC),
	}})
	require.NoError(t, err)
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT available_date FROM "+scratch+
			".stock_fundamentals WHERE ts_code = '600036.SH' AND trade_date = '2024-06-30'").Scan(&available))
	assert.Equal(t, "2024-06-30", available.Format("2006-01-02"))
}

// F5-a 的真库腿：财报修订保留版本、首次披露时间与入库时点。
//
// 判据：
//   - 首写 revision=1、first_announced=公告日；
//   - 同参数重跑**不产生新版本**（revision / ingested_at / 账本行数都不变）；
//   - 内容更正 ⇒ revision+1，first_announced 保持首次值，账本追加整行快照；
//   - 按「第一次入库时点」做 as-of 查询能重放更正前看到的值。
//
// 去掉版本逻辑或把 ingested_at 改成每次刷新，本用例立刻红。
func TestReferenceWriter_PG_UpsertFundamentalsKeepsRevisionLedger(t *testing.T) {
	pool := pgPool(t)
	scratch := scratchSchema(t, pool)
	writer, err := store.NewReferenceWriter(store.PoolWriteDB(pool), store.Options{MarketSchema: scratch})
	require.NoError(t, err)
	ctx := context.Background()

	period := time.Date(2024, 9, 30, 0, 0, 0, 0, time.UTC)
	ann1 := time.Date(2024, 10, 25, 0, 0, 0, 0, time.UTC)
	roe1 := 12.5
	row := market.Fundamental{Symbol: "600036.SH", Date: period, AnnDate: &ann1, ROE: &roe1}

	_, err = writer.UpsertFundamentals(ctx, []market.Fundamental{row})
	require.NoError(t, err)

	var (
		revision       int
		firstAnnounced *time.Time
		firstIngested  time.Time
	)
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT revision, first_announced, ingested_at FROM "+scratch+
			".stock_fundamentals WHERE ts_code = '600036.SH' AND trade_date = $1", period).
		Scan(&revision, &firstAnnounced, &firstIngested))
	assert.Equal(t, 1, revision)
	require.NotNil(t, firstAnnounced, "first_announced must be set on first write")
	assert.Equal(t, "2024-10-25", firstAnnounced.Format("2006-01-02"))

	// 同参数重跑：不产生新版本，ingested_at 不刷新，账本不涨。
	_, err = writer.UpsertFundamentals(ctx, []market.Fundamental{row})
	require.NoError(t, err)
	var ingestedAfter time.Time
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT revision, ingested_at FROM "+scratch+
			".stock_fundamentals WHERE ts_code = '600036.SH' AND trade_date = $1", period).
		Scan(&revision, &ingestedAfter))
	assert.Equal(t, 1, revision, "same-parameter rerun must not bump revision")
	assert.True(t, ingestedAfter.Equal(firstIngested), "same-parameter rerun must not refresh ingested_at")

	var ledger int
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT count(*) FROM "+scratch+".stock_fundamentals_revisions").Scan(&ledger))
	assert.Equal(t, 1, ledger, "only the first write appends a revision row")

	// 更正：披露日与 roe 都变 ⇒ revision 2，first_announced 保持首次值。
	ann2 := time.Date(2024, 11, 5, 0, 0, 0, 0, time.UTC)
	roe2 := 11.0
	_, err = writer.UpsertFundamentals(ctx, []market.Fundamental{{
		Symbol: "600036.SH", Date: period, AnnDate: &ann2, ROE: &roe2,
	}})
	require.NoError(t, err)

	var (
		gotAnn   *time.Time
		gotROE   *float64
		gotFirst *time.Time
	)
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT revision, ann_date, roe, first_announced FROM "+scratch+
			".stock_fundamentals WHERE ts_code = '600036.SH' AND trade_date = $1", period).
		Scan(&revision, &gotAnn, &gotROE, &gotFirst))
	assert.Equal(t, 2, revision, "content change must bump revision")
	require.NotNil(t, gotAnn)
	assert.Equal(t, "2024-11-05", gotAnn.Format("2006-01-02"), "main row must carry the corrected ann_date")
	require.NotNil(t, gotROE)
	assert.InDelta(t, 11.0, *gotROE, 1e-9)
	require.NotNil(t, gotFirst)
	assert.Equal(t, "2024-10-25", gotFirst.Format("2006-01-02"),
		"first_announced must stay at the first observed disclosure, not follow the correction")

	require.NoError(t, pool.QueryRow(ctx,
		"SELECT count(*) FROM "+scratch+".stock_fundamentals_revisions").Scan(&ledger))
	assert.Equal(t, 2, ledger, "correction must append one revision snapshot")

	// as-of 重放：以第一次入库时点为准，看到的是更正前的 roe。
	var replayROE *float64
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT roe FROM `+scratch+`.stock_fundamentals_revisions
		 WHERE ts_code = '600036.SH' AND trade_date = $1 AND ingested_at <= $2
		 ORDER BY revision DESC LIMIT 1`, period, firstIngested).Scan(&replayROE))
	require.NotNil(t, replayROE)
	assert.InDelta(t, 12.5, *replayROE, 1e-9,
		"as-of replay at the first ingest must show the pre-correction value")
}

// 行情面估值的真库腿：`(ts_code, trade_date)` 复合主键去重、缺失列落 NULL
// （nil≠0）、同参数重跑逐字节不变、后到者只覆盖非 NULL 列。
func TestReferenceWriter_PG_UpsertDailyBasicIsIdempotentAndKeepsNulls(t *testing.T) {
	pool := pgPool(t)
	scratch := scratchSchema(t, pool)
	writer, err := store.NewReferenceWriter(store.PoolWriteDB(pool), store.Options{MarketSchema: scratch})
	require.NoError(t, err)
	ctx := context.Background()

	day := time.Date(2024, 3, 1, 0, 0, 0, 0, time.UTC)
	pe, peTTM, pb, totalMV := 10.1, 12.5, 0.9, 1.1e8
	row := store.DailyBasic{
		Symbol: "600036.SH", Date: day,
		PE: &pe, PETTM: &peTTM, PB: &pb, TotalMV: &totalMV,
	}

	written, err := writer.UpsertDailyBasic(ctx, []store.DailyBasic{row})
	require.NoError(t, err)
	assert.Equal(t, 1, written)

	rowHash := func() string {
		var h string
		require.NoError(t, pool.QueryRow(ctx,
			"SELECT md5(row_to_json(d)::text) FROM "+scratch+".daily_basic d").Scan(&h))
		return h
	}
	first := rowHash()

	var (
		gotPE, gotPETTM, gotPB, gotTotalMV *float64
		gotPS, gotDV, gotCirc              *float64
	)
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT pe, pe_ttm, pb, ps, dv_ratio, total_mv, circ_mv FROM "+scratch+
			".daily_basic WHERE ts_code = '600036.SH' AND trade_date = $1", day).
		Scan(&gotPE, &gotPETTM, &gotPB, &gotPS, &gotDV, &gotTotalMV, &gotCirc))
	require.NotNil(t, gotPE)
	require.NotNil(t, gotPETTM)
	require.NotNil(t, gotPB)
	require.NotNil(t, gotTotalMV)
	assert.InDelta(t, 10.1, *gotPE, 1e-9)
	assert.InDelta(t, 12.5, *gotPETTM, 1e-9, "pe_ttm must land in its own column, not pe")
	assert.InDelta(t, 0.9, *gotPB, 1e-9)
	assert.InDelta(t, 1.1e8, *gotTotalMV, 1e-9)
	assert.Nil(t, gotPS, "missing ps must stay NULL (nil≠0)")
	assert.Nil(t, gotDV, "missing dv_ratio must stay NULL (nil≠0)")
	assert.Nil(t, gotCirc, "missing circ_mv must stay NULL (nil≠0)")

	// 同参数重跑：行数不增加、内容逐字节不变。
	written, err = writer.UpsertDailyBasic(ctx, []store.DailyBasic{row})
	require.NoError(t, err)
	assert.Equal(t, 1, written)
	assert.Equal(t, first, rowHash(), "same-parameter rerun must be byte-identical (idempotent upsert)")

	var count int
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT count(*) FROM "+scratch+".daily_basic").Scan(&count))
	assert.Equal(t, 1, count, "composite key must dedupe, not append")

	// 第二轮：只给 pe 新值，NULL 列不许把已写入的 pe_ttm 擦掉。
	newPE := 11.2
	_, err = writer.UpsertDailyBasic(ctx, []store.DailyBasic{{
		Symbol: "600036.SH", Date: day, PE: &newPE,
	}})
	require.NoError(t, err)
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT pe, pe_ttm FROM "+scratch+
			".daily_basic WHERE ts_code = '600036.SH' AND trade_date = $1", day).
		Scan(&pe, &peTTM))
	assert.InDelta(t, 11.2, pe, 1e-9, "non-NULL pe must overwrite")
	assert.InDelta(t, 12.5, peTTM, 1e-9, "NULL pe_ttm must not erase the stored value")

	// 空 ts_code / 零交易日拒写（交易日是主键的一半）。
	_, err = writer.UpsertDailyBasic(ctx, []store.DailyBasic{{Symbol: "600036.SH"}})
	require.Error(t, err)
}

// 市场活跃度（2026-12-16，DATA-MARKET-ACTIVITY）：`(symbol, trade_date, source)`
// 唯一键去重、同参数重跑逐字节不变、缺失列落 NULL 且不擦旧值、`as_of` 刷新。
//
// 为什么需要真库腿：`ON CONFLICT (symbol, trade_date, source)` 依赖 DDL 的
// 唯一约束真实存在，`COALESCE(EXCLUDED.x, a.x)` 的别名写法只有真库能证明。
func TestReferenceWriter_PG_UpsertMarketActivityIsIdempotentAndKeepsNulls(t *testing.T) {
	pool := pgPool(t)
	scratch := scratchSchema(t, pool)
	writer, err := store.NewReferenceWriter(store.PoolWriteDB(pool), store.Options{MarketSchema: scratch})
	require.NoError(t, err)
	ctx := context.Background()

	day := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	asOf := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	turnover, turnoverF, volRatio := 1.5, 2.5, 3.5
	row := store.MarketActivity{
		Symbol: "600519.SH", TradeDate: day,
		TurnoverRate: &turnover, TurnoverRateF: &turnoverF, VolumeRatio: &volRatio,
		Source: "tushare", AsOf: asOf,
	}

	written, err := writer.UpsertMarketActivity(ctx, []store.MarketActivity{row})
	require.NoError(t, err)
	assert.Equal(t, 1, written)

	rowHash := func() string {
		var h string
		require.NoError(t, pool.QueryRow(ctx,
			"SELECT md5(row_to_json(a)::text) FROM "+scratch+".market_activity a").Scan(&h))
		return h
	}
	first := rowHash()

	// 同参数重跑：行数不增加、内容逐字节不变。
	written, err = writer.UpsertMarketActivity(ctx, []store.MarketActivity{row})
	require.NoError(t, err)
	assert.Equal(t, 1, written)
	assert.Equal(t, first, rowHash(), "same-parameter rerun must be byte-identical (idempotent upsert)")

	var count int
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT count(*) FROM "+scratch+".market_activity").Scan(&count))
	assert.Equal(t, 1, count, "unique key must dedupe, not append")

	// 第二轮：只给新 turnover_rate 与新 as_of；另两列本轮没给，不许被擦掉。
	newTurnover := 9.9
	newAsOf := asOf.Add(time.Hour)
	written, err = writer.UpsertMarketActivity(ctx, []store.MarketActivity{{
		Symbol: "600519.SH", TradeDate: day, TurnoverRate: &newTurnover,
		Source: "tushare", AsOf: newAsOf,
	}})
	require.NoError(t, err)
	assert.Equal(t, 1, written)

	var (
		gotTurnover, gotTurnoverF, gotVolRatio *float64
		gotAsOf                                time.Time
	)
	require.NoError(t, pool.QueryRow(ctx,
		"SELECT turnover_rate, turnover_rate_f, volume_ratio, as_of FROM "+scratch+
			".market_activity WHERE symbol = '600519.SH' AND trade_date = $1 AND source = 'tushare'", day).
		Scan(&gotTurnover, &gotTurnoverF, &gotVolRatio, &gotAsOf))
	require.NotNil(t, gotTurnover)
	assert.InDelta(t, 9.9, *gotTurnover, 1e-9, "non-NULL turnover_rate must overwrite")
	require.NotNil(t, gotTurnoverF)
	assert.InDelta(t, 2.5, *gotTurnoverF, 1e-9, "NULL turnover_rate_f must not erase the stored value")
	require.NotNil(t, gotVolRatio)
	assert.InDelta(t, 3.5, *gotVolRatio, 1e-9, "NULL volume_ratio must not erase the stored value")
	assert.True(t, gotAsOf.Equal(newAsOf), "as_of must reflect the latest observation, got %s", gotAsOf)

	// 空 symbol / 零交易日 / 空 source / 零 as_of 全部拒写。
	for i, bad := range []store.MarketActivity{
		{Symbol: "", TradeDate: day, Source: "tushare", AsOf: asOf},
		{Symbol: "600519.SH", TradeDate: time.Time{}, Source: "tushare", AsOf: asOf},
		{Symbol: "600519.SH", TradeDate: day, Source: " ", AsOf: asOf},
		{Symbol: "600519.SH", TradeDate: day, Source: "tushare"},
	} {
		_, err := writer.UpsertMarketActivity(ctx, []store.MarketActivity{bad})
		require.Error(t, err, "invalid row %d must be rejected", i)
	}
}
