package tushare

// 指数日线腿（`index_daily` → `market.index_daily`）的单测。
//
// 钉住三件**会静默出错**的事：
//  1. 单位换算（vol 手 → 股 ×100、amount 千元 → CNY ×1000）——写错量级不会报错，
//     只会让整条指数序列差两个数量级；
//  2. 缺失≠0（可空列 NULL 原样上抛，不折 0）；
//  3. fail-loud：缺必填列 / 有行但全跳过都必须报错，不许以「导入 0 行」伪装成功。

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"tellurion-data/internal/ingest"
)

// indexDailyFieldsHeader 是上游正常返回的列头。
var indexDailyFieldsHeader = []string{
	"ts_code", "trade_date", "open", "high", "low", "close", "pre_close",
	"change", "pct_chg", "vol", "amount",
}

func TestFetchIndexDaily_NormalizesUnitsAndMissingValues(t *testing.T) {
	c, rec := newClient(t, func(api string) ([]string, [][]any) {
		if api != "index_daily" {
			t.Fatalf("unexpected api %q", api)
		}
		return indexDailyFieldsHeader, [][]any{
			// 2026-12-11 沪深300 实测：close=3989.7512、vol=227797541（手）、
			// amount=469911555.0078（千元）。
			{"000300.SH", "20261211", 4010.1, 4020.2, 3980.3, 3989.7512, 4016.9479, -27.1967, -0.677, 227797541.0, 469911555.0078},
			// 可选列缺格（open/high/low/turnover 为 nil）⇒ nil，不折 0。
			{"000905.SH", "20261211", nil, nil, nil, 6000.5, nil, nil, nil, 12345.0, nil},
		}
	})

	rows, err := c.FetchIndexDaily(context.Background(), "000300.SH", "2026-12-01", "2026-12-11")
	if err != nil {
		t.Fatalf("FetchIndexDaily: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}

	first := rows[0]
	if first.Code != "000300.SH" {
		t.Fatalf("code = %q", first.Code)
	}
	if first.TradeDate.Format("2006-01-02") != "2026-12-11" {
		t.Fatalf("trade date = %v", first.TradeDate)
	}
	if first.Close != 3989.7512 {
		t.Fatalf("close = %v, want 3989.7512", first.Close)
	}
	// 手 → 股：227797541 × 100。
	if math.Abs(first.Volume-22779754100) > 1e-6 {
		t.Fatalf("volume = %v, want 22779754100 (vol × 100)", first.Volume)
	}
	if first.Turnover == nil {
		t.Fatal("turnover = nil, want amount × 1000")
	}
	// 千元 → CNY：469911555.0078 × 1000。
	if want := 469911555.0078 * 1000; math.Abs(*first.Turnover-want) > 1e-3 {
		t.Fatalf("turnover = %v, want %v (amount × 1000)", *first.Turnover, want)
	}
	if first.Open == nil || *first.Open != 4010.1 {
		t.Fatalf("open = %v", first.Open)
	}
	if first.Source != IndexDailySourceTushare {
		t.Fatalf("source = %q, want %q", first.Source, IndexDailySourceTushare)
	}
	if !first.AsOf.Equal(fixedNow) {
		t.Fatalf("as_of = %v, want injected clock %v", first.AsOf, fixedNow)
	}

	// 第二行：可选列全 nil（缺失≠0），且 volume 也按 ×100 换算。
	second := rows[1]
	if second.Open != nil || second.High != nil || second.Low != nil || second.Turnover != nil ||
		second.PreClose != nil || second.Change != nil || second.PctChg != nil {
		t.Fatalf("missing optional columns must stay nil, got %+v", second)
	}
	if math.Abs(second.Volume-1234500) > 1e-6 {
		t.Fatalf("volume = %v, want 1234500 (12345 手 × 100)", second.Volume)
	}

	// 请求参数：单指数 + 紧凑日期。
	calls := rec.byAPI("index_daily")
	if len(calls) != 1 {
		t.Fatalf("index_daily calls = %d, want 1", len(calls))
	}
	params := calls[0].Params
	if params["ts_code"] != "000300.SH" {
		t.Fatalf("ts_code param = %v", params["ts_code"])
	}
	if params["start_date"] != "20261201" || params["end_date"] != "20261211" {
		t.Fatalf("date params = %v..%v, want 20261201..20261211", params["start_date"], params["end_date"])
	}
}

func TestFetchIndexDaily_SkipsDirtyRowsButKeepsGoodOnes(t *testing.T) {
	c, _ := newClient(t, func(string) ([]string, [][]any) {
		return indexDailyFieldsHeader, [][]any{
			{"000300.SH", "not-a-date", 1, 1, 1, 4000, 1, 1, 1, 100, 1000},   // 坏日期
			{"", "20261211", 1, 1, 1, 4000, 1, 1, 1, 100, 1000},              // 空身份
			{"000300.SH", "20261211", 1, 1, 1, 0, 1, 1, 1, "--", 1000},       // vol 脏值（close=0 合法）
			{"000300.SH", "20261210", 1, 1, 1, 3950.5, 1, 1, 1, 200, 2000.5}, // 唯一好行
		}
	})

	rows, err := c.FetchIndexDaily(context.Background(), "000300.SH", "20261210", "20261211")
	if err != nil {
		t.Fatalf("FetchIndexDaily: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1 (dirty rows skipped)", len(rows))
	}
	if rows[0].TradeDate.Format("2006-01-02") != "2026-12-10" {
		t.Fatalf("kept row = %v, want the good 2026-12-10 row", rows[0].TradeDate)
	}
}

func TestFetchIndexDaily_AllRowsSkippedFailsLoud(t *testing.T) {
	c, _ := newClient(t, func(string) ([]string, [][]any) {
		return indexDailyFieldsHeader, [][]any{
			{"000300.SH", "", 1, 1, 1, 4000, 1, 1, 1, 100, 1000},
			{"000300.SH", "not-a-date", 1, 1, 1, 4000, 1, 1, 1, 100, 1000},
		}
	})

	_, err := c.FetchIndexDaily(context.Background(), "000300.SH", "20261201", "20261211")
	if err == nil {
		t.Fatal("expected data-quality failure when every row is skipped")
	}
	if !errors.Is(err, ingest.ErrTransportDataQuality) {
		t.Fatalf("err = %v, want ingest.ErrTransportDataQuality", err)
	}
	if !strings.Contains(err.Error(), "全部被跳过") {
		t.Fatalf("err = %v, want the all-skipped diagnostic", err)
	}
}

func TestFetchIndexDaily_MissingRequiredColumnFailsLoud(t *testing.T) {
	// 上游剔除全空列（DBT-07 的根因）：没有 close 列时按名取会返回空串，
	// 折 0 就会写出一条假观测——必须报错。
	fields := []string{"ts_code", "trade_date", "open", "high", "low", "vol", "amount"}
	c, _ := newClient(t, func(string) ([]string, [][]any) {
		return fields, [][]any{
			{"000300.SH", "20261211", 1, 1, 1, 100, 1000},
		}
	})

	_, err := c.FetchIndexDaily(context.Background(), "000300.SH", "20261201", "20261211")
	if err == nil {
		t.Fatal("expected data-quality failure when the close column is missing")
	}
	if !errors.Is(err, ingest.ErrTransportDataQuality) {
		t.Fatalf("err = %v, want ingest.ErrTransportDataQuality", err)
	}
	if !strings.Contains(err.Error(), "close") {
		t.Fatalf("err = %v, want the missing column named", err)
	}
}

func TestFetchIndexDaily_RequiresTsCode(t *testing.T) {
	c, rec := newClient(t, func(string) ([]string, [][]any) {
		t.Fatal("no upstream call expected for a missing ts_code")
		return nil, nil
	})

	_, err := c.FetchIndexDaily(context.Background(), "  ", "20261201", "20261211")
	if err == nil {
		t.Fatal("expected invalid-input failure for a blank ts_code")
	}
	if !errors.Is(err, ingest.ErrTransportInvalidInput) {
		t.Fatalf("err = %v, want ingest.ErrTransportInvalidInput", err)
	}
	if rec.count() != 0 {
		t.Fatalf("upstream calls = %d, want 0", rec.count())
	}
}

func TestFetchIndexDaily_EmptyRangeIsNotAnError(t *testing.T) {
	// 区间内无交易日（真空响应）是合法结果，不是数据质量事故。
	c, _ := newClient(t, func(string) ([]string, [][]any) {
		return indexDailyFieldsHeader, nil
	})

	rows, err := c.FetchIndexDaily(context.Background(), "000300.SH", "20261212", "20261213")
	if err != nil {
		t.Fatalf("FetchIndexDaily: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("got %d rows, want 0", len(rows))
	}
}

func TestProbeIndexDaily_HitsIndexDailyAPI(t *testing.T) {
	c, rec := newClient(t, func(api string) ([]string, [][]any) {
		if api != "index_daily" {
			t.Fatalf("unexpected api %q", api)
		}
		return indexDailyFieldsHeader, nil
	})

	if err := c.ProbeIndexDaily(context.Background(), "000300.SH", "20261204", "20261211"); err != nil {
		t.Fatalf("ProbeIndexDaily: %v", err)
	}
	if got := len(rec.byAPI("index_daily")); got != 1 {
		t.Fatalf("index_daily calls = %d, want 1", got)
	}
}
