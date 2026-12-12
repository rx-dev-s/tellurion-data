package ingest

import "github.com/ruoxizhnya/tellurion-contracts/domain/market"

// Declarations implements Connector.Declarations.
func (a *TushareIndexDailyAdapter) Declarations() []ConnectorDeclaration {
	return []ConnectorDeclaration{
		{
			// 指数日线的收盘价/成交量要等**全日**结束才成立（与个股日线同型），
			// 可见锚点是 trade_date（wire 的 date 列）。
			DataType:      DataTypeIndexDaily,
			TimeSemantics: market.VisibleAfterClose,
			VisibleField:  "trade_date",
			Frequency:     market.FreqSpecDaily,
		},
	}
}

// compile-time proof: this connector satisfies the runtime contract.
var _ DataSourceAdapter = (*TushareIndexDailyAdapter)(nil)
