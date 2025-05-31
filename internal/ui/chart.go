package ui

import (
	"sort"

	"p2p-crypto/internal/domain"
)

// AlignCloseByTime — общие метки времени (мс) и ряды close для двух бирж.
func AlignCloseByTime(a, b []domain.Candle) (timeMs []int64, closeA, closeB []float64) {
	ma := make(map[int64]float64, len(a))
	for _, c := range a {
		ma[c.OpenTimeMs] = c.Close
	}
	mb := make(map[int64]float64, len(b))
	for _, c := range b {
		mb[c.OpenTimeMs] = c.Close
	}
	var keys []int64
	for t := range ma {
		if _, ok := mb[t]; ok {
			keys = append(keys, t)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	for _, t := range keys {
		timeMs = append(timeMs, t)
		closeA = append(closeA, ma[t])
		closeB = append(closeB, mb[t])
	}
	return timeMs, closeA, closeB
}
