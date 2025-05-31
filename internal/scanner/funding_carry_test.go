package scanner

import (
	"testing"
	"time"

	"p2p-crypto/internal/domain"
)

func TestScanFundingCarry(t *testing.T) {
	venues := map[string]map[string]domain.PerpQuote{
		"a": {"BTCUSDT": {Symbol: "BTCUSDT", Bid: 100, Ask: 100.2, FundingRate: 0.0001}},
		"b": {"BTCUSDT": {Symbol: "BTCUSDT", Bid: 100.1, Ask: 100.3, FundingRate: 0.0003}},
	}
	now := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)
	out := ScanFundingCarry(venues, 0, 0, nil, now)
	if len(out) != 1 {
		t.Fatalf("with minCarry 0 want 1 row (positive carry only), got %d", len(out))
	}
	if out[0].LongVenue != "a" || out[0].ShortVenue != "b" {
		t.Fatalf("unexpected best row: %+v", out[0])
	}
	if out[0].CarryUSDPer10k < 1.9 || out[0].CarryUSDPer10k > 2.1 {
		t.Fatalf("CarryUSDPer10k want ~2, got %v", out[0].CarryUSDPer10k)
	}
	if out[0].CarryAPREstPct <= 0 {
		t.Fatalf("CarryAPREstPct want positive, got %v", out[0].CarryAPREstPct)
	}
	all := ScanFundingCarry(venues, -100, 0, nil, now)
	if len(all) != 2 {
		t.Fatalf("with minCarry -100 want both directions, got %d", len(all))
	}
}
