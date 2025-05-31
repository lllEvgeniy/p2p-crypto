package scanner

import (
	"fmt"
	"math"
	"sort"
	"time"

	"p2p-crypto/internal/domain"
)

// FundingCarryOpportunity — дельта-нейтральный carry: лонг перп на LongVenue, шорт на ShortVenue.
// CarryFunding = ShortFunding − LongFunding (те же единицы, что lastFundingRate у бирж: доля за период выплаты).
// CarryFundingPct = CarryFunding×100 — для отображения как «проценты» в одном стиле с колонками funding в UI.
// BasisMidPct = (mid_short − mid_long) / mid_long × 100, mid = (bid+ask)/2.
type FundingCarryOpportunity struct {
	Symbol           string  `json:"symbol"`
	LongVenue        string  `json:"long_venue"`
	ShortVenue       string  `json:"short_venue"`
	LongFundingRate  float64 `json:"long_funding_rate"`
	ShortFundingRate float64 `json:"short_funding_rate"`
	CarryFunding     float64 `json:"carry_funding"`
	CarryFundingPct  float64 `json:"carry_funding_pct"`
	LongMid          float64 `json:"long_mid"`
	ShortMid         float64 `json:"short_mid"`
	BasisMidPct      float64 `json:"basis_mid_pct"`
	Key              string  `json:"key"`
	LongNextFundingMsk  string `json:"long_next_funding_msk"`
	ShortNextFundingMsk string `json:"short_next_funding_msk"`
	// MinutesToNextFunding — минут до ближайшего funding на любой ноге; -1 если время неизвестно.
	MinutesToNextFunding int `json:"minutes_to_next_funding"`
	// CarryUSDPer10k — оценка $ за один период funding на номинал 10k USDT (carry_funding × 10000).
	CarryUSDPer10k float64 `json:"carry_usd_per_10k"`
	// CarryAPREstPct — грубый APR: carry_funding_pct × периодов/сутки × 365 (по умолчанию 3×8h).
	CarryAPREstPct float64 `json:"carry_apr_est_pct"`
	// CarryMinusBasisPct — carry_funding_pct − |basis_mid_pct| (один период, если базис «съест» вход).
	CarryMinusBasisPct float64 `json:"carry_minus_basis_pct"`
}

// DefaultFundingPeriodsPerDay — для APR, если интервал выплат не известен (типично 8h на CEX).
const DefaultFundingPeriodsPerDay = 3.0

// ScanFundingCarry — все упорядоченные пары площадок по символу с положительным carry.
// minCarryPct: порог по carry_funding_pct (уже ×100); 0 — без нижней границы по carry.
// maxBasisAbsPct: если > 0, отбрасываем строки с |basis_mid_pct| > порога (узкий ценовой коридор).
func ScanFundingCarry(venues map[string]map[string]domain.PerpQuote, minCarryPct, maxBasisAbsPct float64, symbolFilter map[string]struct{}, now time.Time) []FundingCarryOpportunity {
	if now.IsZero() {
		now = time.Now()
	}
	symVenues := make(map[string]map[string]domain.PerpQuote)
	for venue, m := range venues {
		if m == nil {
			continue
		}
		for sym, q := range m {
			if symVenues[sym] == nil {
				symVenues[sym] = make(map[string]domain.PerpQuote)
			}
			symVenues[sym][venue] = q
		}
	}

	var out []FundingCarryOpportunity
	for sym, vm := range symVenues {
		if symbolFilter != nil {
			if _, ok := symbolFilter[sym]; !ok {
				continue
			}
		}
		if len(vm) < 2 {
			continue
		}
		venueNames := sortedKeysPerp(vm)
		for _, longV := range venueNames {
			lq := vm[longV]
			for _, shortV := range venueNames {
				if longV == shortV {
					continue
				}
				sq := vm[shortV]
				midL := midPrice(lq.Bid, lq.Ask)
				midS := midPrice(sq.Bid, sq.Ask)
				if midL <= 0 || midS <= 0 {
					continue
				}
				basisPct := (midS - midL) / midL * 100.0
				if maxBasisAbsPct > 0 && math.Abs(basisPct) > maxBasisAbsPct {
					continue
				}
				carry := sq.FundingRate - lq.FundingRate
				carryPct := carry * 100.0
				if carryPct < minCarryPct {
					continue
				}
				absBasis := math.Abs(basisPct)
				out = append(out, FundingCarryOpportunity{
					Symbol:              sym,
					LongVenue:           longV,
					ShortVenue:          shortV,
					LongFundingRate:     lq.FundingRate,
					ShortFundingRate:    sq.FundingRate,
					CarryFunding:        carry,
					CarryFundingPct:     carryPct,
					LongMid:             midL,
					ShortMid:            midS,
					BasisMidPct:         basisPct,
					Key:                 fmt.Sprintf("%s|%s|%s", sym, longV, shortV),
					LongNextFundingMsk:  formatNextFundingMSK(lq.NextFundingTimeMs),
					ShortNextFundingMsk: formatNextFundingMSK(sq.NextFundingTimeMs),
					MinutesToNextFunding: minutesToNextFunding(now, lq.NextFundingTimeMs, sq.NextFundingTimeMs),
					CarryUSDPer10k:      carry * 10000.0,
					CarryAPREstPct:        carryPct * DefaultFundingPeriodsPerDay * 365.0,
					CarryMinusBasisPct:    carryPct - absBasis,
				})
			}
		}
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].CarryFundingPct != out[j].CarryFundingPct {
			return out[i].CarryFundingPct > out[j].CarryFundingPct
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func midPrice(bid, ask float64) float64 {
	if bid <= 0 || ask <= 0 {
		return 0
	}
	return (bid + ask) / 2.0
}

func minutesToNextFunding(now time.Time, msLegs ...int64) int {
	nowMs := now.UnixMilli()
	var best int64
	for _, ms := range msLegs {
		if ms <= 0 {
			continue
		}
		d := ms - nowMs
		if d < 0 {
			continue
		}
		if best == 0 || d < best {
			best = d
		}
	}
	if best == 0 {
		return -1
	}
	return int((best + 59_999) / 60_000)
}

func formatNextFundingMSK(ms int64) string {
	if ms <= 0 {
		return ""
	}
	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		return ""
	}
	return time.UnixMilli(ms).In(loc).Format("02.01.2006 15:04") + " MSK"
}
