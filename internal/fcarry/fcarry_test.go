package fcarry

import (
	"testing"

	"p2p-crypto/internal/domain"
)

func TestBestDirectedCarry(t *testing.T) {
	b := domain.PerpQuote{Symbol: "BTCUSDT", Bid: 100, Ask: 100, FundingRate: 0.0001}
	y := domain.PerpQuote{Symbol: "BTCUSDT", Bid: 101, Ask: 101, FundingRate: 0.0003}
	c, _, long, short := BestDirectedCarry(b, y)
	// long bin short bybit: 0.0003-0.0001 = 0.0002 -> 0.02%
	// long bybit short bin: 0.0001-0.0003 = negative
	if long != "binance" || short != "bybit" {
		t.Fatalf("expected long binance short bybit, got %s %s", long, short)
	}
	if c < 0.019 || c > 0.021 {
		t.Fatalf("carry %% want ~0.02 got %v", c)
	}
}
