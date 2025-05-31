package domain

// PerpQuote — USDT-M перп: лучший bid/ask и текущая ставка funding (дробь за период выплаты, как в API биржи).
type PerpQuote struct {
	Symbol      string
	Bid         float64
	Ask         float64
	FundingRate float64
	MarkPrice   float64 // 0 если биржа не отдала в том же ответе
	// NextFundingTimeMs — Unix ms момента следующего funding; 0 если биржа не отдала.
	NextFundingTimeMs int64
}
