package app

import (
	"strconv"
	"strings"

	"p2p-crypto/internal/config"
	"p2p-crypto/internal/scanner"
)

// EffectiveMinMax: как в CLI — если в .env задан SCAN_MIN_EDGE_PCT / SCAN_MAX_EDGE_PCT, они перекрывают флаги.
func EffectiveMinMax(env map[string]string, flagMin, flagMax float64) (min, max float64) {
	min = flagMin
	max = flagMax
	if v := strings.TrimSpace(config.GetenvWithMap(env, "SCAN_MIN_EDGE_PCT", "")); v != "" {
		if f, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64); err == nil {
			min = f
		}
	}
	if v := strings.TrimSpace(config.GetenvWithMap(env, "SCAN_MAX_EDGE_PCT", "")); v != "" {
		if f, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64); err == nil {
			max = f
		}
	}
	return min, max
}

// SymbolFilterFromEnvOrFlag — CSV из -symbols или SCAN_SYMBOLS.
func SymbolFilterFromEnvOrFlag(env map[string]string, flagCSV string) map[string]struct{} {
	if strings.TrimSpace(flagCSV) != "" {
		return scanner.ParseSymbolFilter(flagCSV)
	}
	if csv := strings.TrimSpace(config.GetenvWithMap(env, "SCAN_SYMBOLS", "")); csv != "" {
		return scanner.ParseSymbolFilter(csv)
	}
	return nil
}
