package ui

import (
	"sync"
	"time"
)

const defaultFundingHistoryCap = 240 // ~2h при poll 30s

// FundingHistoryPoint — один снимок carry/basis по связке.
type FundingHistoryPoint struct {
	TsMs             int64   `json:"ts_ms"`
	CarryPct         float64 `json:"carry_pct"`
	BasisPct         float64 `json:"basis_pct"`
	CarryMinusBasis  float64 `json:"carry_minus_basis_pct"`
	CarryAPREstPct   float64 `json:"carry_apr_est_pct"`
}

// FundingHistory — кольцевой буфер последних точек по ключу symbol|long|short.
type FundingHistory struct {
	mu   sync.RWMutex
	cap  int
	data map[string][]FundingHistoryPoint
}

func NewFundingHistory(cap int) *FundingHistory {
	if cap < 16 {
		cap = defaultFundingHistoryCap
	}
	return &FundingHistory{cap: cap, data: make(map[string][]FundingHistoryPoint)}
}

func fundingHistKey(symbol, longV, shortV string) string {
	return symbol + "|" + longV + "|" + shortV
}

// Record добавляет точку для каждой строки скана.
func (h *FundingHistory) Record(rows []TrackedFundingCarryRow, now time.Time) {
	if h == nil || len(rows) == 0 {
		return
	}
	ts := now.UnixMilli()
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, row := range rows {
		k := fundingHistKey(row.Symbol, row.LongVenue, row.ShortVenue)
		net := row.CarryMinusBasisPct
		if net == 0 && row.CarryFundingPct != 0 {
			net = row.CarryFundingPct - absF(row.BasisMidPct)
		}
		pt := FundingHistoryPoint{
			TsMs:            ts,
			CarryPct:        row.CarryFundingPct,
			BasisPct:        row.BasisMidPct,
			CarryMinusBasis: net,
			CarryAPREstPct:  row.CarryAPREstPct,
		}
		sl := h.data[k]
		sl = append(sl, pt)
		if len(sl) > h.cap {
			sl = sl[len(sl)-h.cap:]
		}
		h.data[k] = sl
	}
}

// Series возвращает копию ряда для API.
func (h *FundingHistory) Series(symbol, longV, shortV string) []FundingHistoryPoint {
	if h == nil {
		return nil
	}
	k := fundingHistKey(symbol, longV, shortV)
	h.mu.RLock()
	defer h.mu.RUnlock()
	sl := h.data[k]
	if len(sl) == 0 {
		return nil
	}
	out := make([]FundingHistoryPoint, len(sl))
	copy(out, sl)
	return out
}

func absF(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}
