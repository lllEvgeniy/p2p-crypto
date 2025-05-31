package scanner

import (
	"fmt"
	"sort"

	"p2p-crypto/internal/domain"
)

// CountPerpSymbolsWithMinVenues — сколько символов встречается минимум на n площадках.
func CountPerpSymbolsWithMinVenues(venues map[string]map[string]domain.PerpQuote, n int) int {
	if n < 1 {
		return 0
	}
	symVenues := make(map[string]int)
	for _, m := range venues {
		if m == nil {
			continue
		}
		for sym := range m {
			symVenues[sym]++
		}
	}
	cnt := 0
	for _, c := range symVenues {
		if c >= n {
			cnt++
		}
	}
	return cnt
}

// FilterPerpBySymbols — ограничение по CSV-символам.
func FilterPerpBySymbols(in []PerpCrossOpportunity, allow map[string]struct{}) []PerpCrossOpportunity {
	if allow == nil {
		return in
	}
	var out []PerpCrossOpportunity
	for _, x := range in {
		if _, ok := allow[x.Symbol]; ok {
			out = append(out, x)
		}
	}
	return out
}

// PerpCrossOpportunity — кросс-перп: купить по ask на BuyVenue, продать по bid на SellVenue + funding обеих сторон.
type PerpCrossOpportunity struct {
	Symbol string `json:"symbol"`

	BuyVenue  string  `json:"buy_venue"`
	SellVenue string  `json:"sell_venue"`
	BuyAsk    float64 `json:"buy_ask"`
	SellBid   float64 `json:"sell_bid"`

	BestEdgePct   float64 `json:"best_edge_pct"`
	BestDirection string  `json:"best_direction"`

	BuyFundingRate  float64 `json:"buy_funding_rate"`
	SellFundingRate float64 `json:"sell_funding_rate"`
}

// ScanPerpMultiVenues — та же логика, что ScanMultiVenues, но для PerpQuote и с полями funding.
func ScanPerpMultiVenues(venues map[string]map[string]domain.PerpQuote, minEdgePct, maxEdgePct float64) []PerpCrossOpportunity {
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

	var out []PerpCrossOpportunity
	for sym, vm := range symVenues {
		if len(vm) < 2 {
			continue
		}
		venueNames := sortedKeysPerp(vm)
		var best PerpCrossOpportunity
		bestEdge := -1.0
		first := true

		for _, buyV := range venueNames {
			bq := vm[buyV]
			for _, sellV := range venueNames {
				if buyV == sellV {
					continue
				}
				sq := vm[sellV]
				edge := edgePctBuyASellB(bq.Ask, sq.Bid)
				if first || edge > bestEdge {
					first = false
					bestEdge = edge
					best = PerpCrossOpportunity{
						Symbol:          sym,
						BuyVenue:        buyV,
						SellVenue:       sellV,
						BuyAsk:          bq.Ask,
						SellBid:         sq.Bid,
						BestEdgePct:     edge,
						BestDirection:   fmt.Sprintf("buy_%s_sell_%s", buyV, sellV),
						BuyFundingRate:  bq.FundingRate,
						SellFundingRate: sq.FundingRate,
					}
				}
			}
		}

		if bestEdge < minEdgePct {
			continue
		}
		if maxEdgePct > 0 && bestEdge > maxEdgePct {
			continue
		}
		out = append(out, best)
	}

	sort.Slice(out, func(i, j int) bool {
		return out[i].BestEdgePct > out[j].BestEdgePct
	})
	return out
}

func sortedKeysPerp(m map[string]domain.PerpQuote) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
