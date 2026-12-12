package tushare

// 指数日线取数腿（`index_daily` → `market.index_daily`）。
//
// 归属迁移（2026-12-13）：这张表的 DDL / 写入 / connector 原先在 core
// （Migration 057，`tellurion:pkg/storage/postgres.go`），而 core 已无任何数据
// connector（`pkg/data` 于 2026-11-08 退役），表在真库 0 行、`GET /api/market/index`
// 恒空。现由本仓接管，core 侧只读。
//
// 单位换算**只在这里**（同 `daily` 腿）：tushare `index_daily` 的 `vol` 是**手**、
// `amount` 是**千元**，规范层是股 / CNY（2026-10-16 实测校准：沪深300 成分股
// 当日量额求和 vs index_daily 原值，×100 / ×1000 后比值 0.949 / 0.951）。
//   - volume = vol × sharesPerLot（100），round —— 浮点表示误差会让下游整数
//     校验判整批损坏（与 `FetchDailyOHLCV` 同口径）；
//   - turnover = amount × cnyPerAmountUnit（1000），**不 round** —— 源侧带元以下
//     真实精度；amount 缺失 = 未披露 ⇒ nil，不折 0。
//
// 缺失≠0：除 `close` / `volume`（库内 NOT NULL）外数值列一律 `*float64`，nil 原样
// 上抛。有行但全被跳过 ⇒ 数据质量哨兵（fail-loud）；真空响应（区间内无交易日）
// 才是合法的 0 行。

import (
	"context"
	"math"
	"strings"
	"time"

	"github.com/ruoxizhnya/tellurion-contracts/domain/market"
)

// IndexDailySourceTushare 是 `market.index_daily.source` 的 tushare 取值。
const IndexDailySourceTushare = "tushare"

// indexDailyFields 取全部落库列（`vol` / `amount` 是源侧列名，归一后改名
// volume / turnover）。
const indexDailyFields = "ts_code,trade_date,open,high,low,close,pre_close,change,pct_chg,vol,amount"

// indexDailySkipped 是 normalize 的跳过计数（可空数值列 nil 照常入库，不计入）。
type indexDailySkipped struct {
	BadCode  int // ts_code 为空（身份不完整）
	BadDate  int // trade_date 不可解析（PIT 身份不完整）
	BadValue int // close / vol 非 nil 但不可解析或非有限（脏值）
}

// Skipped 是总跳过行数。
func (n indexDailySkipped) Skipped() int { return n.BadCode + n.BadDate + n.BadValue }

// FetchIndexDaily 取单只指数在 [startDate, endDate] 内的日线。
//
// 日期接受 `YYYYMMDD` 与 `YYYY-MM-DD`；空 = 不限（由调用方保证有界，见
// `TushareIndexDailyAdapter` 的跨度上限）。`ts_code` 必填：全市场指数扫描
// 不在本腿的语义里（tushare `index_daily` 的 ts_code 是单值参数）。
func (c *Client) FetchIndexDaily(ctx context.Context, tsCode, startDate, endDate string) ([]market.IndexDaily, error) {
	tsCode = strings.TrimSpace(tsCode)
	if tsCode == "" {
		return nil, invalidInput("index_daily ts_code 必填（单指数取数，不支持全市场扫描）")
	}
	params := map[string]interface{}{"ts_code": tsCode}
	if s := strings.TrimSpace(startDate); s != "" {
		params["start_date"] = compactDate(s)
	}
	if s := strings.TrimSpace(endDate); s != "" {
		params["end_date"] = compactDate(s)
	}

	resp, err := c.call(ctx, "index_daily", params, indexDailyFields)
	if err != nil {
		return nil, err
	}
	rows, skipped, err := normalizeIndexDaily(resp, c.now().UTC())
	if err != nil {
		return nil, err
	}
	if err := indexDailyAllSkippedError(tsCode, len(resp.Data.Items), skipped); err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return rows, nil
}

// ProbeIndexDaily 是只取不落的连通性探针（不 normalize、不落库）。
func (c *Client) ProbeIndexDaily(ctx context.Context, tsCode, startDate, endDate string) error {
	params := map[string]interface{}{"ts_code": strings.TrimSpace(tsCode)}
	if s := strings.TrimSpace(startDate); s != "" {
		params["start_date"] = compactDate(s)
	}
	if s := strings.TrimSpace(endDate); s != "" {
		params["end_date"] = compactDate(s)
	}
	_, err := c.call(ctx, "index_daily", params, indexDailyFields)
	return err
}

// normalizeIndexDaily 把 index_daily 响应转成规范层行。
//
// 口径：
//   - `ts_code` / `trade_date` / `close` / `vol` 缺列 ⇒ 数据质量哨兵（身份或
//     NOT NULL 列缺失，折 0 会写出一条假观测）；
//   - `close` / `vol` 非 nil 但不可解析 / 非有限 ⇒ 跳过该行（脏值不进库）；
//   - 其余数值列缺列或缺格 ⇒ nil（缺失≠0）。
func normalizeIndexDaily(resp *response, asOf time.Time) ([]market.IndexDaily, indexDailySkipped, error) {
	if err := requireFields(resp, "ts_code", "trade_date", "close", "vol"); err != nil {
		return nil, indexDailySkipped{}, err
	}
	iCode := columnIndex(resp, "ts_code")
	iDate := columnIndex(resp, "trade_date")
	iOpen := columnIndex(resp, "open")
	iHigh := columnIndex(resp, "high")
	iLow := columnIndex(resp, "low")
	iClose := columnIndex(resp, "close")
	iPreClose := columnIndex(resp, "pre_close")
	iChange := columnIndex(resp, "change")
	iPctChg := columnIndex(resp, "pct_chg")
	iVol := columnIndex(resp, "vol")
	iAmount := columnIndex(resp, "amount")

	var (
		out     []market.IndexDaily
		skipped indexDailySkipped
	)
	for _, item := range resp.Data.Items {
		code := strings.TrimSpace(tushareCell(item, iCode))
		if code == "" {
			skipped.BadCode++
			continue
		}
		d, ok := parseTradeDateCell(tushareCell(item, iDate))
		if !ok {
			skipped.BadDate++
			continue
		}
		closeV, closeOK := tushareFloatOK(item, iClose)
		volV, volOK := tushareFloatOK(item, iVol)
		if !closeOK || !volOK {
			skipped.BadValue++
			continue
		}
		// vol 手 → 股（round，与 daily 腿同口径）。
		volume := math.Round(volV * sharesPerLot)
		out = append(out, market.IndexDaily{
			Code:      code,
			TradeDate: d,
			Open:      fieldFloatPtr(item, iOpen),
			High:      fieldFloatPtr(item, iHigh),
			Low:       fieldFloatPtr(item, iLow),
			Close:     closeV,
			PreClose:  fieldFloatPtr(item, iPreClose),
			Change:    fieldFloatPtr(item, iChange),
			PctChg:    fieldFloatPtr(item, iPctChg),
			Volume:    volume,
			Turnover:  scaleAmount(item, iAmount),
			Source:    IndexDailySourceTushare,
			AsOf:      asOf,
		})
	}
	return out, skipped, nil
}

// scaleAmount 把 amount（千元）折成规范层 turnover（CNY）；缺失 = nil。
//
// 与 `normalizeDailyOHLCV` 同口径：源侧该格为空 = 未披露，落库写 NULL、读面读回
// nil，**绝不折 0**。不取整：源侧 amount 带元以下真实精度。
func scaleAmount(item []any, idx int) *float64 {
	v := fieldFloatPtr(item, idx)
	if v == nil {
		return nil
	}
	scaled := *v * cnyPerAmountUnit
	return &scaled
}

// indexDailyAllSkippedError 是 fail-loud 闸门：有行却一行都没能入库时拒绝静默
// 成功（上游形状/格式变故，不许以「导入 0 行」伪装成功）。真空响应不在此列。
func indexDailyAllSkippedError(tsCode string, items int, skipped indexDailySkipped) error {
	if items == 0 || skipped.Skipped() < items {
		return nil
	}
	return dataQuality("指数日线 %s：index_daily 响应返回 %d 行但全部被跳过（坏代码 %d / 坏日期 %d / 脏值 %d）——上游形状/格式变故，拒绝以「导入 0 行」伪装成功",
		tsCode, items, skipped.BadCode, skipped.BadDate, skipped.BadValue)
}
