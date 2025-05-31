package ui

import (
	"math"
	"sync"
	"time"

	"p2p-crypto/internal/scanner"
)

// PerpTracker — коридор по перп-связке (symbol|buy|sell) с порогами edge.
type PerpTracker struct {
	mu        sync.Mutex
	firstSeen map[string]time.Time
	enterPct  float64
	exitPct   float64
}

func NewPerpTracker(enterPct, exitPct float64) *PerpTracker {
	if math.IsInf(enterPct, -1) {
		exitPct = math.Inf(-1)
	} else if exitPct > enterPct {
		exitPct = enterPct
	}
	return &PerpTracker{
		firstSeen: make(map[string]time.Time),
		enterPct:  enterPct,
		exitPct:   exitPct,
	}
}

func perpOppKey(o scanner.PerpCrossOpportunity) string {
	return o.Symbol + "|" + o.BuyVenue + "|" + o.SellVenue
}

// TrackedPerpRow — перп-возможность + коридор.
type TrackedPerpRow struct {
	scanner.PerpCrossOpportunity
	CorridorSince string `json:"corridor_since"`
	CorridorSec   int64  `json:"corridor_seconds"`
}

// Apply — см. Tracker.Apply для спота.
func (t *PerpTracker) Apply(ops []scanner.PerpCrossOpportunity, now time.Time) []TrackedPerpRow {
	t.mu.Lock()
	defer t.mu.Unlock()

	cur := make(map[string]scanner.PerpCrossOpportunity, len(ops))
	for _, o := range ops {
		cur[perpOppKey(o)] = o
	}
	for k := range t.firstSeen {
		if _, ok := cur[k]; !ok {
			delete(t.firstSeen, k)
		}
	}
	for k, o := range cur {
		e := o.BestEdgePct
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

	out := make([]TrackedPerpRow, 0, len(ops))
	for _, o := range ops {
		k := perpOppKey(o)
		fs, active := t.firstSeen[k]
		row := TrackedPerpRow{PerpCrossOpportunity: o}
		if active {
			row.CorridorSince = fs.UTC().Format(time.RFC3339)
			row.CorridorSec = int64(now.Sub(fs).Seconds())
		}
		out = append(out, row)
	}
	return out
}
