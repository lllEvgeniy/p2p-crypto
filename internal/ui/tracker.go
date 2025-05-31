package ui

import (
	"math"
	"sync"
	"time"

	"p2p-crypto/internal/scanner"
)

// Tracker — «коридор» по связке symbol|buy|sell: время с момента входа по порогу edge (и опционально гистерезис выхода).
type Tracker struct {
	mu        sync.Mutex
	firstSeen map[string]time.Time
	// enterPct — минимальный best_edge_pct для начала/продолжения коридора (math.Inf(-1) = без порога по edge).
	enterPct float64
	// exitPct — ниже этого edge коридор сбрасывается; обычно exitPct <= enterPct (гистерезис).
	exitPct float64
}

// NewTracker: enterPct = math.Inf(-1) отключает порог (достаточно попадания в выдачу сканера).
// exitPct должен быть <= enterPct; иначе приводится к enterPct.
func NewTracker(enterPct, exitPct float64) *Tracker {
	if math.IsInf(enterPct, -1) {
		exitPct = math.Inf(-1)
	} else if exitPct > enterPct {
		exitPct = enterPct
	}
	return &Tracker{
		firstSeen: make(map[string]time.Time),
		enterPct:  enterPct,
		exitPct:   exitPct,
	}
}

func oppKey(o scanner.CrossOpportunity) string {
	return o.Symbol + "|" + o.BuyVenue + "|" + o.SellVenue
}

// TrackedRow — возможность + время в коридоре.
type TrackedRow struct {
	scanner.CrossOpportunity
	CorridorSince string `json:"corridor_since"`
	CorridorSec   int64  `json:"corridor_seconds"`
}

// Apply обновляет состояние и возвращает строки с corridor_seconds.
func (t *Tracker) Apply(ops []scanner.CrossOpportunity, now time.Time) []TrackedRow {
	t.mu.Lock()
	defer t.mu.Unlock()

	cur := make(map[string]scanner.CrossOpportunity, len(ops))
	for _, o := range ops {
		cur[oppKey(o)] = o
	}
	// выпали из выдачи — коридор обнуляется
	for k := range t.firstSeen {
		if _, ok := cur[k]; !ok {
			delete(t.firstSeen, k)
		}
	}
	// порог по edge (+ гистерезис выхода)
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

	out := make([]TrackedRow, 0, len(ops))
	for _, o := range ops {
		k := oppKey(o)
		fs, active := t.firstSeen[k]
		row := TrackedRow{CrossOpportunity: o}
		if active {
			row.CorridorSince = fs.UTC().Format(time.RFC3339)
			row.CorridorSec = int64(now.Sub(fs).Seconds())
		}
		out = append(out, row)
	}
	return out
}
