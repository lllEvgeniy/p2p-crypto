package kucoin

import "strings"

// ToKuCoinMarketSymbol: BTCUSDT -> BTC-USDT (для candles API).
func ToKuCoinMarketSymbol(merged string) string {
	merged = strings.ToUpper(strings.TrimSpace(merged))
	if merged == "" {
		return ""
	}
	quotes := []string{"USDT", "USDC", "BTC", "ETH", "BNB", "EUR", "TRY", "BRL", "FDUSD", "TUSD", "DAI", "USD1"}
	for _, q := range quotes {
		if strings.HasSuffix(merged, q) && len(merged) > len(q) {
			return merged[:len(merged)-len(q)] + "-" + q
		}
	}
	return ""
}
