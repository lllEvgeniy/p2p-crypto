package fcarry

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"p2p-crypto/internal/config"
)

// Config — funding carry только binance ↔ bybit.
type Config struct {
	Symbol string

	EnterCarryPct float64 // carry_funding_pct (×100), вход в пару
	ExitCarryPct  float64 // выход, когда текущий carry < этого значения
	MaxBasisAbsPct float64 // 0 = не фильтровать; иначе |basis_mid_pct| <= порог

	NotionalUSDT float64 // номинал на ногу (USDT), объём в базе от mid
	DryRun       bool

	BinanceFAPI string
	BybitURL    string

	BinanceKey    string
	BinanceSecret string
	BybitKey      string
	BybitSecret   string

	PollInterval time.Duration
	HTTPTimeout  time.Duration
}

// LoadConfigFromEnv — префикс FCARRY_* (см. .env.example).
func LoadConfigFromEnv(env map[string]string) (Config, error) {
	var c Config
	c.Symbol = strings.ToUpper(strings.TrimSpace(config.GetenvWithMap(env, "FCARRY_SYMBOL", "")))
	if c.Symbol == "" {
		return c, fmt.Errorf("FCARRY_SYMBOL обязателен (например BTCUSDT)")
	}

	parseF := func(key, def string) float64 {
		v := strings.TrimSpace(config.GetenvWithMap(env, key, def))
		f, _ := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64)
		return f
	}

	c.EnterCarryPct = parseF("FCARRY_ENTER_CARRY_PCT", "")
	if c.EnterCarryPct == 0 {
		return c, fmt.Errorf("FCARRY_ENTER_CARRY_PCT должен быть > 0 (например 0.02)")
	}
	c.ExitCarryPct = parseF("FCARRY_EXIT_CARRY_PCT", "")
	if c.ExitCarryPct >= c.EnterCarryPct {
		return c, fmt.Errorf("FCARRY_EXIT_CARRY_PCT должен быть < FCARRY_ENTER_CARRY_PCT (гистерезис)")
	}
	c.MaxBasisAbsPct = parseF("FCARRY_MAX_BASIS_ABS_PCT", "0")

	c.NotionalUSDT = parseF("FCARRY_NOTIONAL_USDT", "")
	if c.NotionalUSDT <= 0 {
		return c, fmt.Errorf("FCARRY_NOTIONAL_USDT должен быть > 0")
	}

	dry := strings.TrimSpace(strings.ToLower(config.GetenvWithMap(env, "FCARRY_DRY_RUN", "1")))
	c.DryRun = dry == "1" || dry == "true" || dry == "yes" || dry == "on"

	c.BinanceFAPI = config.GetenvWithMap(env, "BINANCE_FAPI_BASE", "https://fapi.binance.com")
	c.BybitURL = config.GetenvWithMap(env, "BYBIT_API_BASE", "https://api.bybit.com")

	c.BinanceKey = strings.TrimSpace(config.GetenvWithMap(env, "FCARRY_BINANCE_API_KEY", ""))
	c.BinanceSecret = strings.TrimSpace(config.GetenvWithMap(env, "FCARRY_BINANCE_API_SECRET", ""))
	c.BybitKey = strings.TrimSpace(config.GetenvWithMap(env, "FCARRY_BYBIT_API_KEY", ""))
	c.BybitSecret = strings.TrimSpace(config.GetenvWithMap(env, "FCARRY_BYBIT_API_SECRET", ""))

	if !c.DryRun {
		if c.BinanceKey == "" || c.BinanceSecret == "" {
			return c, fmt.Errorf("боевой режим: задайте FCARRY_BINANCE_API_KEY и FCARRY_BINANCE_API_SECRET")
		}
		if c.BybitKey == "" || c.BybitSecret == "" {
			return c, fmt.Errorf("боевой режим: задайте FCARRY_BYBIT_API_KEY и FCARRY_BYBIT_API_SECRET")
		}
	}

	c.PollInterval = config.ParseDurationFlexible(config.GetenvWithMap(env, "FCARRY_POLL_INTERVAL", "30s"), 30*time.Second)
	c.HTTPTimeout = config.ParseDurationFlexible(config.GetenvWithMap(env, "HTTP_TIMEOUT", ""), 30*time.Second)

	return c, nil
}

// Logf пишет в stderr с префиксом.
func Logf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "[fcarry] "+format+"\n", args...)
}
