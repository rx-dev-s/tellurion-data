package ingest

// `tushare_index_daily` 的声明 + 取数形状测试。
//
// 重点不是「Fetch 会返回行」，而是**边界必须响亮失败**：全市场扫描（0 个或多个
// ts_code）、隐式最新一日（零值日期）、越界跨度都不许被静默解释成某个默认窗口。

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ruoxizhnya/tellurion-contracts/domain/market"
	"github.com/stretchr/testify/require"
)

// fakeIndexDailyTransport 只覆盖 index_daily 一条腿，其余方法由
// stubTushareTransport 兜底（单位门/注册门从不取数）。
type fakeIndexDailyTransport struct {
	stubTushareTransport
	rows     []market.IndexDaily
	err      error
	probeErr error
	gotCode  string
	gotStart string
	gotEnd   string
	probes   int
}

func (f *fakeIndexDailyTransport) FetchIndexDaily(_ context.Context, tsCode, startDate, endDate string) ([]market.IndexDaily, error) {
	f.gotCode = tsCode
	f.gotStart = startDate
	f.gotEnd = endDate
	return f.rows, f.err
}

func (f *fakeIndexDailyTransport) ProbeIndexDaily(context.Context, string, string, string) error {
	f.probes++
	return f.probeErr
}

func TestTushareIndexDailyAdapter_SchemaShape(t *testing.T) {
	a := NewTushareIndexDailyAdapter(nil)
	require.Equal(t, "tushare_index_daily", a.Name())
	require.Equal(t, []string{DataTypeIndexDaily}, a.SupportedTypes())
	require.False(t, a.Enabled(), "nil transport ⇒ disabled")

	s, err := a.Schema(DataTypeIndexDaily)
	require.NoError(t, err)

	byName := map[string]SchemaField{}
	for _, f := range s.Fields {
		byName[f.Name] = f
	}
	require.Equal(t, "date", byName["trade_date"].Type, "trade_date 是可见锚点列（date）")
	require.True(t, byName["trade_date"].Required)
	require.True(t, byName["ts_code"].Required)

	// close / volume 是库内 NOT NULL ⇒ 声明必填且单位明确。
	require.True(t, byName["close"].Required)
	require.Equal(t, "yuan", byName["close"].Unit)
	require.True(t, byName["volume"].Required)
	require.Equal(t, "share", byName["volume"].Unit, "volume 的规范层单位是股")
	require.Equal(t, "lot", byName["volume"].SourceUnit)
	require.Equal(t, 100.0, byName["volume"].Scale, "源侧手 → 股 ×100（声明与传输层同一口径）")

	require.Equal(t, "yuan", byName["turnover"].Unit, "turnover 的规范层单位是 CNY")
	require.Equal(t, "thousand_yuan", byName["turnover"].SourceUnit)
	require.Equal(t, 1000.0, byName["turnover"].Scale, "源侧千元 → CNY ×1000")
	require.False(t, byName["turnover"].Required, "缺失≠0：turnover 可空")

	for _, name := range []string{"open", "high", "low", "pre_close", "change", "pct_chg"} {
		f, ok := byName[name]
		require.True(t, ok, "声明必须覆盖落库列 %s", name)
		require.False(t, f.Required, "%s 可空（上游未发布时写 NULL）", name)
	}

	_, err = a.Schema(DataTypeOHLCDaily)
	require.ErrorIs(t, err, ErrUnsupported)
}

func TestTushareIndexDailyAdapter_DeclarationIsAfterCloseAnchored(t *testing.T) {
	decls := NewTushareIndexDailyAdapter(nil).Declarations()
	require.Len(t, decls, 1)
	d := decls[0]
	require.Equal(t, DataTypeIndexDaily, d.DataType)
	require.Equal(t, market.VisibleAfterClose, d.TimeSemantics)
	require.Equal(t, "trade_date", d.VisibleField)
	require.Equal(t, market.FreqSpecDaily, d.Frequency)
}

func TestTushareIndexDailyAdapter_FetchMapsRows(t *testing.T) {
	closePtr := func(v float64) *float64 { return &v }
	asOf := time.Date(2026, 12, 11, 9, 30, 0, 0, time.UTC)
	transport := &fakeIndexDailyTransport{rows: []market.IndexDaily{
		{
			Code:      "000300.SH",
			TradeDate: time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC),
			Close:     3989.7512,
			Volume:    22779754100,
			Open:      closePtr(4010.1),
			Turnover:  closePtr(469911555007.8),
			Source:    "tushare",
			AsOf:      asOf,
		},
	}}
	a := NewTushareIndexDailyAdapter(transport)
	require.True(t, a.Enabled())

	resp, err := a.Fetch(context.Background(), FetchRequest{
		DataType:  DataTypeIndexDaily,
		Symbols:   []string{"000300.SH"},
		StartDate: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.Equal(t, "tushare_index_daily", resp.Source)
	require.Len(t, resp.Items, 1)
	require.Equal(t, "000300.SH", transport.gotCode)
	require.Equal(t, "20261201", transport.gotStart)
	require.Equal(t, "20261211", transport.gotEnd)

	item := resp.Items[0]
	require.Equal(t, "000300.SH", item.Symbol)
	require.Equal(t, 3989.7512, item.Data["close"])
	require.Equal(t, 22779754100.0, item.Data["volume"])
	require.Nil(t, item.Data["high"], "缺失列保持 nil（缺失≠0）")
	require.Nil(t, item.Data["change"])
	require.Equal(t, 4010.1, item.Data["open"])
}

func TestTushareIndexDailyAdapter_FetchRejectsOutOfScopeRequests(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	base := func() FetchRequest {
		return FetchRequest{
			DataType:  DataTypeIndexDaily,
			Symbols:   []string{"000300.SH"},
			StartDate: day(1),
			EndDate:   day(11),
		}
	}

	cases := map[string]func(*FetchRequest){
		"no symbol (market-wide scan is out of scope)": func(r *FetchRequest) { r.Symbols = nil },
		"two symbols":                          func(r *FetchRequest) { r.Symbols = []string{"000300.SH", "000905.SH"} },
		"zero start date (no implicit latest)": func(r *FetchRequest) { r.StartDate = time.Time{} },
		"zero end date":                        func(r *FetchRequest) { r.EndDate = time.Time{} },
		"end before start":                     func(r *FetchRequest) { r.EndDate = day(1); r.StartDate = day(2) },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			transport := &fakeIndexDailyTransport{}
			a := NewTushareIndexDailyAdapter(transport)
			req := base()
			mutate(&req)
			_, err := a.Fetch(context.Background(), req)
			require.Error(t, err)
			require.Empty(t, transport.gotCode, "参数不合法时不许打上游")
		})
	}

	t.Run("span over the per-call ceiling must be sharded", func(t *testing.T) {
		transport := &fakeIndexDailyTransport{}
		a := NewTushareIndexDailyAdapter(transport)
		req := base()
		req.StartDate = day(1).AddDate(0, 0, -indexDailyMaxSpanDays)
		_, err := a.Fetch(context.Background(), req)
		require.Error(t, err)
		require.Contains(t, err.Error(), "shard")
		require.Empty(t, transport.gotCode)
	})

	t.Run("wrong data type", func(t *testing.T) {
		a := NewTushareIndexDailyAdapter(&fakeIndexDailyTransport{})
		req := base()
		req.DataType = DataTypeOHLCDaily
		_, err := a.Fetch(context.Background(), req)
		require.ErrorIs(t, err, ErrUnsupported)
	})
}

func TestTushareIndexDailyAdapter_HealthCheck(t *testing.T) {
	a := NewTushareIndexDailyAdapter(nil)
	require.Error(t, a.HealthCheck(context.Background()), "nil transport 不能自报健康")

	transport := &fakeIndexDailyTransport{}
	a = NewTushareIndexDailyAdapter(transport)
	require.NoError(t, a.HealthCheck(context.Background()))
	require.Equal(t, 1, transport.probes)

	transport.probeErr = errors.New("boom")
	require.ErrorIs(t, NewTushareIndexDailyAdapter(transport).HealthCheck(context.Background()), ErrUpstreamUnavailable)
}
