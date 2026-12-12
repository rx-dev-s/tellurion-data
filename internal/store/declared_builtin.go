package store

// 本文件是**内置 connector 的读面形状**（DATA-READ-SPEC-REGISTRY 的内置那一半）。
//
// 为什么需要单独一处：模块式声明（`ingest.SourceModule.ReadSpecs`）只覆盖
// **外部**数据源；内置 connector 的 data_type 由本仓随二进制发布，注册门甚至
// 禁止模块替它们声明写/读形状（`attachWriteSpecs` 的 builtin-shadow 拒收）。
// 于是「内置类型要能经 `GET /declared/{data_type}` 读出去」只能由本仓静态
// 登记一份可执行的 `ReadSpec`——与 `write.go` 的 `writeSpecs` 同一条纪律：
// 内置形状只有一处。
//
// 口径与模块声明一致（`internal/store/declaredread.go` 三条硬规则）：列集/
// 区间列/可见锚点全部来自这里的声明，读面逐列点名取数、NULL 原样出、
// PIT 只认 `VisibleColumn <= as_of`。

// BuiltinReadSpecs 返回内置 connector 的读面形状（装配层把它与
// `assembly.ReadSpecs(registry)` 合并后交给 `NewDeclaredReader`）。
//
// 今天只有 `index_daily`（2026-12-13 从 core 迁入）：`market.index_daily` 的
// 可见锚点是 `as_of`（取数时刻，B 集），区间列是 `trade_date`，排序键是
// `(code, trade_date)`（与 `UNIQUE (code, trade_date)` 一致，保证同输入同顺序）。
func BuiltinReadSpecs() []ReadSpec {
	return []ReadSpec{
		{
			DataType: "index_daily",
			Table:    "index_daily",
			Columns: []string{
				"code", "trade_date", "open", "high", "low", "close", "pre_close",
				"change", "pct_chg", "volume", "turnover", "source", "as_of",
			},
			KeyColumns:    []string{"code", "trade_date"},
			TimeColumn:    "trade_date",
			VisibleColumn: "as_of",
		},
	}
}
