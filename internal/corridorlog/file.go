package corridorlog

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"p2p-crypto/internal/config"
	"p2p-crypto/internal/ui"
)

var writeMu sync.Mutex

// AppendSpotIf пишет строку в path для каждой строки: в коридоре (CorridorSince задан) и edge > minEdgePct.
func AppendSpotIf(path string, minEdgePct float64, rows []ui.TrackedRow, now time.Time) {
	if strings.TrimSpace(path) == "" {
		return
	}
	for _, row := range rows {
		if row.CorridorSince == "" {
			continue
		}
		if row.BestEdgePct <= minEdgePct {
			continue
		}
		line := fmt.Sprintf("%s SPOT symbol=%s edge=%.4f%% corridor_sec=%d buy=%s sell=%s since=%s dir=%s\n",
			now.UTC().Format(time.RFC3339Nano),
			row.Symbol, row.BestEdgePct, row.CorridorSec,
			row.BuyVenue, row.SellVenue, row.CorridorSince, row.BestDirection,
		)
		appendLine(path, line)
	}
}

// AppendFutIf — то же для перпов.
func AppendFutIf(path string, minEdgePct float64, rows []ui.TrackedPerpRow, now time.Time) {
	if strings.TrimSpace(path) == "" {
		return
	}
	for _, row := range rows {
		if row.CorridorSince == "" {
			continue
		}
		if row.BestEdgePct <= minEdgePct {
			continue
		}
		line := fmt.Sprintf("%s FUT symbol=%s edge=%.4f%% corridor_sec=%d buy=%s sell=%s since=%s dir=%s fund_buy=%.6f fund_sell=%.6f\n",
			now.UTC().Format(time.RFC3339Nano),
			row.Symbol, row.BestEdgePct, row.CorridorSec,
			row.BuyVenue, row.SellVenue, row.CorridorSince, row.BestDirection,
			row.BuyFundingRate, row.SellFundingRate,
		)
		appendLine(path, line)
	}
}

// AppendFundingCarryIf — строка при активном коридоре и carry_funding_pct > minCarryPct (строго >).
func AppendFundingCarryIf(path string, minCarryPct float64, rows []ui.TrackedFundingCarryRow, now time.Time) {
	if strings.TrimSpace(path) == "" {
		return
	}
	for _, row := range rows {
		if row.CorridorSince == "" {
			continue
		}
		if row.CarryFundingPct <= minCarryPct {
			continue
		}
		net := row.CarryMinusBasisPct
		if net == 0 {
			b := row.BasisMidPct
			if b < 0 {
				b = -b
			}
			net = row.CarryFundingPct - b
		}
		line := fmt.Sprintf("%s FUND_CARRY symbol=%s long=%s short=%s carry_pct=%.6f basis_mid_pct=%.4f net_pct=%.4f apr_est=%.2f usd10k=%.4f mins_next=%d corridor_sec=%d since=%s fund_long=%.8f fund_short=%.8f long_fund_msk=%q short_fund_msk=%q\n",
			now.UTC().Format(time.RFC3339Nano),
			row.Symbol, row.LongVenue, row.ShortVenue, row.CarryFundingPct, row.BasisMidPct, net,
			row.CarryAPREstPct, row.CarryUSDPer10k, row.MinutesToNextFunding, row.CorridorSec, row.CorridorSince,
			row.LongFundingRate, row.ShortFundingRate,
			row.LongNextFundingMsk, row.ShortNextFundingMsk,
		)
		appendLine(path, line)
	}
}

func appendLine(path, line string) {
	writeMu.Lock()
	defer writeMu.Unlock()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		log.Printf("corridorlog: %s: %v", path, err)
		return
	}
	defer f.Close()
	if _, err := f.WriteString(line); err != nil {
		log.Printf("corridorlog: write: %v", err)
	}
}

// MinFundingCarryLogFromEnv — SCAN_FUNDING_CARRY_LOG_MIN_CARRY_PCT (строго > в AppendFundingCarryIf); пусто = 0.
func MinFundingCarryLogFromEnv(env map[string]string) float64 {
	v := strings.TrimSpace(config.GetenvWithMap(env, "SCAN_FUNDING_CARRY_LOG_MIN_CARRY_PCT", ""))
	if v == "" {
		return 0
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0
	}
	return f
}

// MinEdgeFromEnv — SCAN_CORRIDOR_DEBUG_MIN_EDGE_PCT, по умолчанию 2 (строго «более 2%» через > в вызывающем коде: порог 2 → пишем при edge > 2).
func MinEdgeFromEnv(env map[string]string) float64 {
	v := strings.TrimSpace(config.GetenvWithMap(env, "SCAN_CORRIDOR_DEBUG_MIN_EDGE_PCT", ""))
	if v == "" {
		return 2
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 2
	}
	return f
}
