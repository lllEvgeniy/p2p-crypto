package scanner

import (
	"fmt"
	"sort"
	"strings"

	"p2p-crypto/internal/domain"
)

// CrossOpportunity — лучший мгновенный спред по символу среди всех пар площадок:
// купить по ask на BuyVenue, продать по bid на SellVenue.
type CrossOpportunity struct {
	Symbol string `json:"symbol"`

	BuyVenue  string  `json:"buy_venue"`
	SellVenue string  `json:"sell_venue"`
	BuyAsk    float64 `json:"buy_ask"`
	SellBid   float64 `json:"sell_bid"`

	BestEdgePct float64 `json:"best_edge_pct"`

	// BestDirection: buy_<venue>_sell_<venue> (для логов и быстрого чтения).
	BestDirection string `json:"best_direction"`
}

// ScanMultiVenues для каждого символа, который есть минимум на двух площадках,
// ищет лучший направленный спред среди всех пар (A→B), A≠B.
// maxEdgePct <= 0 — без верхнего ограничения.
func ScanMultiVenues(venues map[string]map[string]domain.SpotQuote, minEdgePct, maxEdgePct float64) []CrossOpportunity {
	// symbol -> venue -> quote
	symVenues := make(map[string]map[string]domain.SpotQuote)
	for venue, m := range venues {
		if m == nil {
			continue
		}
		for sym, q := range m {
			if symVenues[sym] == nil {
				symVenues[sym] = make(map[string]domain.SpotQuote)
			}
			symVenues[sym][venue] = q
		}
	}

	var out []CrossOpportunity
	for sym, vm := range symVenues {
		if len(vm) < 2 {
			continue
		}
		venueNames := sortedKeys(vm)
		var best CrossOpportunity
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
					best = CrossOpportunity{
						Symbol:        sym,
						BuyVenue:      buyV,
						SellVenue:     sellV,
						BuyAsk:        bq.Ask,
						SellBid:       sq.Bid,
						BestEdgePct:   edge,
						BestDirection: fmt.Sprintf("buy_%s_sell_%s", buyV, sellV),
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

func sortedKeys(m map[string]domain.SpotQuote) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func edgePctBuyASellB(askA, bidB float64) float64 {
	if askA <= 0 || bidB <= 0 {
		return 0
	}
	return (bidB - askA) / askA * 100.0
}

// ParseSymbolFilter — опционально ограничить символы (CSV), пусто = все общие.
func ParseSymbolFilter(csv string) map[string]struct{} {
	csv = strings.TrimSpace(csv)
	if csv == "" {
		return nil
	}
	out := make(map[string]struct{})
	for _, p := range strings.Split(csv, ",") {
		s := strings.ToUpper(strings.TrimSpace(p))
		if s != "" {
			out[s] = struct{}{}
		}
	}
	return out
}

func FilterBySymbols(in []CrossOpportunity, allow map[string]struct{}) []CrossOpportunity {
	if allow == nil {
		return in
	}
	var out []CrossOpportunity
	for _, x := range in {
		if _, ok := allow[x.Symbol]; ok {
			out = append(out, x)
		}
	}
	return out
}

// CountSymbolsWithMinVenues — сколько символов встречается минимум на n площадках.
func CountSymbolsWithMinVenues(venues map[string]map[string]domain.SpotQuote, n int) int {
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
