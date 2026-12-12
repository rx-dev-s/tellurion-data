package ingest

// TushareIndexDailyAdapter serves the index daily bar layer (DataTypeIndexDaily)
// from the Tushare index_daily API, persisted in market.index_daily.
//
// 归属迁移（2026-12-13）：这张表原先由 core 拥有（Migration 057），core 侧已无
// connector（`pkg/data` 退役），真库 0 行。现本仓是它唯一的写者（参考数据腿
// `index_daily`，`store.ReferenceWriter.UpsertIndexDaily`），core 只读。
//
// 为什么仍然建 adapter（而不是只加一条参考数据腿）：
//   - 注册面需要「index_daily 这个 data_type 的形状与可见语义」有唯一声明处
//     （Schema / Declarations），否则注册门里它是空白；
//   - 与 `tushare_daily_basic` 同型：独立名字 = 独立的启停粒度
//     （`DATA_SOURCES` 不列它即关闸、`DATA_SOURCE_TUSHARE_INDEX_DAILY_*` 不与
//     tushare 主门的开关混用），且不碰 OHLCV 链。
//
// ⚠️ 写面口径（如实声明，别当另一条活跃写路）：`market.index_daily` 属 B 集
// （`as_of` 锚点、无 `visible_at`），点位管线（`/ingest/points`）对它一律
// `ErrWriteTableNotInASet`；作业侧 `index_daily` 由 `syncjob.ReferenceRunner`
// 在参数解析前分流（同 `daily_basic`），本 adapter 的 Fetch 只服务声明自证与
// 健康探针。

import (
	"context"
	"fmt"
	"strconv"
	"time"
)

// indexDailyMaxSpanDays 是单次 Fetch 允许的日历日跨度上限。
//
// 理由（我们的配额/续传保护，不是上游文档化限额）：单指数单次请求约
// 270 行/年，跨度越大越接近上游单次行数上限，且中途失败无法续传。400 天
// 覆盖一个同步窗口；更长的历史由调用方分片。与 `dailyBasicMaxSpanDays` 同型。
const indexDailyMaxSpanDays = 400

// TushareIndexDailyAdapter wraps the TushareClient's index_daily import face
// as a DataSourceAdapter.
type TushareIndexDailyAdapter struct {
	AdapterBase
	client TushareTransport
}

// NewTushareIndexDailyAdapter constructs a TushareIndexDailyAdapter. A nil
// transport (TUSHARE_TOKEN not configured) yields a disabled adapter.
func NewTushareIndexDailyAdapter(client TushareTransport) *TushareIndexDailyAdapter {
	return &TushareIndexDailyAdapter{
		AdapterBase: NewAdapterBase("tushare_index_daily", client != nil),
		client:      client,
	}
}

// Type implements DataSourceAdapter.Type.
func (a *TushareIndexDailyAdapter) Type() AdapterType { return AdapterTypeHTTP }

// SupportedTypes implements DataSourceAdapter.SupportedTypes.
func (a *TushareIndexDailyAdapter) SupportedTypes() []string {
	return []string{DataTypeIndexDaily}
}

// Schema implements DataSourceAdapter.Schema.
//
// `trade_date` 是可见时间锚点（after_close 声明的载体，类型 date）；
// `ts_code` 是身份列（同时承载在 DataItem.Symbol）。`close` / `volume` 必填
// （库内 NOT NULL），其余数值列可空（NULL = 上游未发布，缺失≠0）。
//
// 单位声明与传输层换算同源：`volume` 是股（源侧手，Scale=100）、`turnover`
// 是 CNY（源侧千元，Scale=1000）；`source` / `as_of` 不是上游字段，由写面
// 盖章，不进 wire schema（与 `tushare_daily_basic` 同口径）。
func (a *TushareIndexDailyAdapter) Schema(dataType string) (DataSchema, error) {
	if dataType != DataTypeIndexDaily {
		return DataSchema{}, fmt.Errorf("%w: tushare_index_daily does not serve %s", ErrUnsupported, dataType)
	}
	return DataSchema{
		DataType: DataTypeIndexDaily,
		Fields: []SchemaField{
			{Name: "ts_code", Type: "string", Required: true},
			{Name: "trade_date", Type: "date", Required: true},
			{Name: "open", Type: "float", Required: false, Unit: "yuan"},
			{Name: "high", Type: "float", Required: false, Unit: "yuan"},
			{Name: "low", Type: "float", Required: false, Unit: "yuan"},
			{Name: "close", Type: "float", Required: true, Unit: "yuan"},
			{Name: "pre_close", Type: "float", Required: false, Unit: "yuan"},
			{Name: "change", Type: "float", Required: false, Unit: "yuan"},
			{Name: "pct_chg", Type: "float", Required: false, Unit: "percent"},
			{Name: "volume", Type: "float", Required: true, Unit: "share", SourceUnit: "lot", Scale: 100},
			{Name: "turnover", Type: "float", Required: false, Unit: "yuan", SourceUnit: "thousand_yuan", Scale: 1000},
		},
	}, nil
}

// Fetch implements DataSourceAdapter.Fetch.
//
// Scope 是「单指数 + 日期区间」：`Symbols` 必须恰有一个 ts_code（全市场指数
// 扫描不在本腿语义里），`StartDate` / `EndDate` 必填（零值即缺省不行——隐式
// 「最新一日」是隐藏默认值），跨度 ≤ indexDailyMaxSpanDays。
func (a *TushareIndexDailyAdapter) Fetch(ctx context.Context, req FetchRequest) (*FetchResponse, error) {
	if err := Validate(req); err != nil {
		return nil, err
	}
	if req.DataType != DataTypeIndexDaily {
		return nil, fmt.Errorf("%w: tushare_index_daily: %s", ErrUnsupported, req.DataType)
	}
	if a.client == nil {
		return nil, fmt.Errorf("tushare_index_daily adapter: nil client")
	}
	if len(req.Symbols) != 1 {
		return nil, fmt.Errorf(
			"tushare_index_daily: Symbols must contain exactly one index ts_code (got %d)", len(req.Symbols))
	}
	tsCode := req.Symbols[0]
	start, end, err := indexDailyDateRange(req)
	if err != nil {
		return nil, err
	}

	rows, err := a.client.FetchIndexDaily(ctx, tsCode, start.Format("20060102"), end.Format("20060102"))
	if err != nil {
		return nil, fmt.Errorf("tushare_index_daily fetch %s: %w", tsCode, err)
	}
	items := make([]DataItem, 0, len(rows))
	for _, r := range rows {
		items = append(items, DataItem{
			Symbol:    r.Code,
			TradeTime: r.TradeDate,
			Data: map[string]interface{}{
				"ts_code":    r.Code,
				"trade_date": r.TradeDate,
				"open":       derefOrNil(r.Open),
				"high":       derefOrNil(r.High),
				"low":        derefOrNil(r.Low),
				"close":      r.Close,
				"pre_close":  derefOrNil(r.PreClose),
				"change":     derefOrNil(r.Change),
				"pct_chg":    derefOrNil(r.PctChg),
				"volume":     r.Volume,
				"turnover":   derefOrNil(r.Turnover),
				"source":     r.Source,
				"as_of":      r.AsOf,
			},
		})
	}
	return &FetchResponse{
		Source:    a.Name(),
		Items:     items,
		FetchedAt: time.Now().UTC(),
	}, nil
}

// indexDailyDateRange 解析并校验 Fetch 的日期范围：起止必填（隐式「最新一日」
// 是隐藏默认值），跨度 ≤ indexDailyMaxSpanDays。归一到自然日零点。
func indexDailyDateRange(req FetchRequest) (time.Time, time.Time, error) {
	start, end := req.StartDate, req.EndDate
	if start.IsZero() || end.IsZero() {
		return time.Time{}, time.Time{}, fmt.Errorf(
			"tushare_index_daily: StartDate/EndDate required (date range scope; no implicit latest)")
	}
	if end.Before(start) {
		return time.Time{}, time.Time{}, fmt.Errorf(
			"tushare_index_daily: EndDate %s before StartDate %s",
			end.Format("2006-01-02"), start.Format("2006-01-02"))
	}
	if int(end.Sub(start).Hours()/24)+1 > indexDailyMaxSpanDays {
		return time.Time{}, time.Time{}, fmt.Errorf(
			"tushare_index_daily: range %s..%s exceeds %d calendar days (shard the request)",
			start.Format("2006-01-02"), end.Format("2006-01-02"), indexDailyMaxSpanDays)
	}
	return time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC),
		time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC), nil
}

// HealthCheck implements DataSourceAdapter.HealthCheck.
//
// Probes the last 7 calendar days of 沪深300 with a fetch-only call;空区间
// （节假日）也是连通性成立的证据。失败包 ErrUpstreamUnavailable。
func (a *TushareIndexDailyAdapter) HealthCheck(ctx context.Context) error {
	if a.client == nil {
		return fmt.Errorf("tushare_index_daily adapter: nil client")
	}
	probeCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	end := time.Now().UTC()
	start := end.AddDate(0, 0, -7)
	if err := a.client.ProbeIndexDaily(probeCtx, "000300.SH",
		start.Format("20060102"), end.Format("20060102")); err != nil {
		return fmt.Errorf("%w: tushare_index_daily: %v", ErrUpstreamUnavailable, err)
	}
	return nil
}

// RateLimit implements DataSourceAdapter.RateLimit.
func (a *TushareIndexDailyAdapter) RateLimit() RateLimitConfig {
	return RateLimitConfig{
		RequestsPerMinute: 200, // same ceiling as the tushare market adapter
		Burst:             10,
	}
}

// String renders a debug-friendly summary.
func (a *TushareIndexDailyAdapter) String() string {
	return "TushareIndexDailyAdapter{name=" + a.Name() + ", enabled=" + strconv.FormatBool(a.Enabled()) + "}"
}
