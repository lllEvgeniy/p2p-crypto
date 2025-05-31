package fcarry

import (
	"math"
	"strconv"
	"strings"
)

// FormatQty formats base-asset quantity for exchange APIs (no scientific notation).
func FormatQty(qty float64, step float64) string {
	if qty <= 0 {
		return "0"
	}
	dec := decimalsFromStep(step)
	s := strconv.FormatFloat(qty, 'f', dec, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "" || s == "-" {
		return "0"
	}
	return s
}

func decimalsFromStep(step float64) int {
	if step <= 0 {
		return 8
	}
	// шаг вида 0.001 → 3 знака после запятой
	s := strconv.FormatFloat(step, 'f', 12, 64)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	i := strings.IndexByte(s, '.')
	if i < 0 {
		return 0
	}
	return len(s) - i - 1
}

// MergeQtyFromNotional — объём в базовом активе: min по двум площадкам после floor к шагу каждой биржи.
func MergeQtyFromNotional(notionalUSDT, midLong, midShort, stepLong, minLong, stepShort, minShort float64) float64 {
	if midLong <= 0 || midShort <= 0 || notionalUSDT <= 0 {
		return 0
	}
	qL := notionalUSDT / midLong
	qS := notionalUSDT / midShort
	fL := floorStep(qL, stepLong, minLong)
	fS := floorStep(qS, stepShort, minShort)
	q := math.Min(fL, fS)
	if q <= 0 {
		return 0
	}
	q = floorStep(q, stepLong, minLong)
	q = floorStep(q, stepShort, minShort)
	return q
}

func floorStep(qty, step, minQty float64) float64 {
	if step <= 0 || qty <= 0 {
		return 0
	}
	n := math.Floor(qty/step + 1e-12)
	q := n * step
	if minQty > 0 && q < minQty {
		return 0
	}
	return q
}
