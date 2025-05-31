package domain

// SpotQuote — лучшие bid/ask по споту.
type SpotQuote struct {
	Symbol string
	Bid    float64
	Ask    float64
}
