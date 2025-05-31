package ui

import (
	"math"
	"sync"
	"time"

	"p2p-crypto/internal/scanner"
)

// FundingCarryTracker — «коридор» по carry_funding_pct для связки long|short.
type FundingCarryTracker struct {
	mu        sync.Mutex
	firstSeen map[string]time.Time
	enterPct  float64
	exitPct   float64
}

func NewFundingCarryTracker(enterPct, exitPct float64) *FundingCarryTracker {
	if math.IsInf(enterPct, -1) {
		exitPct = math.Inf(-1)
	} else if exitPct > enterPct {
		exitPct = enterPct
	}
	return &FundingCarryTracker{
		firstSeen: make(map[string]time.Time),
		enterPct:  enterPct,
		exitPct:   exitPct,
	}
}

func fundingCarryKey(o scanner.FundingCarryOpportunity) string {
	return o.Key
}

// TrackedFundingCarryRow — funding-carry + время в коридоре по carry.
type TrackedFundingCarryRow struct {
	scanner.FundingCarryOpportunity
	CorridorSince string `json:"corridor_since"`
	CorridorSec   int64  `json:"corridor_seconds"`
}

// Apply — аналог PerpTracker, метрика = CarryFundingPct.
func (t *FundingCarryTracker) Apply(ops []scanner.FundingCarryOpportunity, now time.Time) []TrackedFundingCarryRow {
	t.mu.Lock()
	defer t.mu.Unlock()

	cur := make(map[string]scanner.FundingCarryOpportunity, len(ops))
	for _, o := range ops {
		cur[fundingCarryKey(o)] = o
	}
	for k := range t.firstSeen {
		if _, ok := cur[k]; !ok {
			delete(t.firstSeen, k)
		}
	}
	for k, o := range cur {
		e := o.CarryFundingPct
		_, seen := t.firstSeen[k]
		if seen {
			if e < t.exitPct {
				delete(t.firstSeen, k)
			}
		} else {
			if e >= t.enterPct {
				t.firstSeen[k] = now
			}
		}
	}

	out := make([]TrackedFundingCarryRow, 0, len(ops))
	for _, o := range ops {
		k := fundingCarryKey(o)
		fs, active := t.firstSeen[k]
		row := TrackedFundingCarryRow{FundingCarryOpportunity: o}
		if active {
			row.CorridorSince = fs.UTC().Format(time.RFC3339)
			row.CorridorSec = int64(now.Sub(fs).Seconds())
		}
		out = append(out, row)
	}
	return out
}
