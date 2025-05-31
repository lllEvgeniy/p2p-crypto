package ui

import (
	"math"
	"testing"
	"time"

	"p2p-crypto/internal/scanner"
)

func opp(symbol, buy, sell string, edge float64) scanner.CrossOpportunity {
	return scanner.CrossOpportunity{
		Symbol: symbol, BuyVenue: buy, SellVenue: sell,
		BuyAsk: 1, SellBid: 1, BestEdgePct: edge, BestDirection: "x",
	}
}

func TestTracker_LegacyNoThreshold(t *testing.T) {
	tr := NewTracker(math.Inf(-1), math.Inf(-1))
	t0 := time.Unix(1000, 0)
	t1 := t0.Add(30 * time.Second)
	ops := []scanner.CrossOpportunity{opp("BTCUSDT", "a", "b", 0.5)}
	out := tr.Apply(ops, t0)
	if len(out) != 1 || out[0].CorridorSec != 0 {
		t.Fatalf("first tick: %+v", out[0])
	}
	out = tr.Apply(ops, t1)
	if out[0].CorridorSec != 30 {
		t.Fatalf("want 30s corridor, got %d", out[0].CorridorSec)
	}
}

func TestTracker_EnterThreshold(t *testing.T) {
	tr := NewTracker(1.0, 1.0)
	t0 := time.Unix(1000, 0)
	t1 := t0.Add(10 * time.Second)
	t2 := t1.Add(10 * time.Second)

	out := tr.Apply([]scanner.CrossOpportunity{opp("X", "a", "b", 0.5)}, t0)
	if out[0].CorridorSec != 0 {
		t.Fatalf("below enter: want 0s, got %d", out[0].CorridorSec)
	}
	out = tr.Apply([]scanner.CrossOpportunity{opp("X", "a", "b", 1.2)}, t1)
	if out[0].CorridorSec != 0 {
		t.Fatalf("first enter tick should start timer at 0 elapsed this poll")
	}
	out = tr.Apply([]scanner.CrossOpportunity{opp("X", "a", "b", 1.2)}, t2)
	if out[0].CorridorSec != 10 {
		t.Fatalf("want 10s in corridor, got %d", out[0].CorridorSec)
	}
}

func TestTracker_Hysteresis(t *testing.T) {
	tr := NewTracker(1.0, 0.4)
	ts := time.Unix(1000, 0)

	tr.Apply([]scanner.CrossOpportunity{opp("X", "a", "b", 1.2)}, ts)
	tr.Apply([]scanner.CrossOpportunity{opp("X", "a", "b", 0.5)}, ts.Add(time.Second)) // still >= exit 0.4
	out := tr.Apply([]scanner.CrossOpportunity{opp("X", "a", "b", 0.5)}, ts.Add(5*time.Second))
	if out[0].CorridorSec != 5 {
		t.Fatalf("hysteresis keep: want 5s, got %d", out[0].CorridorSec)
	}
	out = tr.Apply([]scanner.CrossOpportunity{opp("X", "a", "b", 0.35)}, ts.Add(10*time.Second))
	if out[0].CorridorSec != 0 {
		t.Fatalf("below exit: corridor reset, got %d", out[0].CorridorSec)
	}
}
