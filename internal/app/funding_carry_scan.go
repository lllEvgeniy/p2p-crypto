package app

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"p2p-crypto/internal/config"
	"p2p-crypto/internal/scanner"
)

// FundingCarryFilterParams — пороги для списка funding-carry (без URL бирж: те же, что в PerpScanParams).
type FundingCarryFilterParams struct {
	MinCarryPct    float64 // по carry_funding_pct (×100 от сырого funding)
	MaxBasisAbsPct float64 // 0 = не фильтровать по базису
}

// RunFundingCarryScan — лонг/шорт по разнице funding; те же котировки, что у перп-сканера.
func RunFundingCarryScan(httpClient *http.Client, p PerpScanParams, f FundingCarryFilterParams) (ops []scanner.FundingCarryOpportunity, st PerpScanStats, err error) {
	venues, st, err := LoadPerpVenues(httpClient, p)
	if err != nil {
		return nil, st, err
	}
	ops = scanner.ScanFundingCarry(venues, f.MinCarryPct, f.MaxBasisAbsPct, p.SymbolFilter, time.Now())
	return ops, st, nil
}

// LoadFundingCarryFilterFromEnv — SCAN_FUNDING_CARRY_MIN_CARRY_PCT, SCAN_FUNDING_CARRY_MAX_BASIS_ABS_PCT.
func LoadFundingCarryFilterFromEnv(env map[string]string) FundingCarryFilterParams {
	var out FundingCarryFilterParams
	if v := strings.TrimSpace(config.GetenvWithMap(env, "SCAN_FUNDING_CARRY_MIN_CARRY_PCT", "")); v != "" {
		if f, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64); err == nil {
			out.MinCarryPct = f
		}
	}
	if v := strings.TrimSpace(config.GetenvWithMap(env, "SCAN_FUNDING_CARRY_MAX_BASIS_ABS_PCT", "")); v != "" {
		if f, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64); err == nil && f > 0 {
			out.MaxBasisAbsPct = f
		}
	}
	return out
}
