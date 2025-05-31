package app

import (
	"fmt"
	"maps"
	"net/http"
	"strconv"
	"strings"

	"p2p-crypto/internal/config"
	"p2p-crypto/internal/domain"
	"p2p-crypto/internal/exchange/binance"
	"p2p-crypto/internal/exchange/bybit"
	"p2p-crypto/internal/exchange/defillama"
	"p2p-crypto/internal/exchange/kucoin"
	"p2p-crypto/internal/exchange/okx"
	"p2p-crypto/internal/scanner"
)

// ScanParams — параметры одного прогона сканера.
type ScanParams struct {
	BinanceURL string
	BybitURL   string
	KucoinURL  string
	OkxURL     string
	SkipKucoin bool
	SkipOkx    bool

	MinEdgePct float64
	MaxEdgePct float64

	SymbolFilter map[string]struct{}

	// DexCoinBySymbol — опционально: площадка «dex» (DefiLlama coingecko mid ± спред).
	// Ключ — символ как на CEX (BTCUSDT), значение — id CoinGecko (bitcoin). nil = выключено.
	DexLlamaBase     string
	DexHalfSpreadBps float64
	DexCoinBySymbol  map[string]string
}

// ScanStats — счётчики для отчёта/UI.
type ScanStats struct {
	BinancePairs int
	BybitPairs   int
	KucoinPairs  int
	OkxPairs     int
	Symbols2Plus int
	// KucoinErr — если KuCoin включён, но запрос не удался: скан всё равно идёт без этой площадки.
	KucoinErr string
	OkxErr    string

	DexPairs int
	DexErr   string
}

// RunScan загружает стаканы со всех площадок и возвращает возможности.
func RunScan(httpClient *http.Client, p ScanParams) (venues map[string]map[string]domain.SpotQuote, ops []scanner.CrossOpportunity, st ScanStats, err error) {
	bn, err := binance.FetchAllSpotBookTickers(httpClient, p.BinanceURL)
	if err != nil {
		return nil, nil, st, fmt.Errorf("binance: %w", err)
	}
	st.BinancePairs = len(bn)

	bb, err := bybit.FetchAllSpotTickers(httpClient, p.BybitURL)
	if err != nil {
		return nil, nil, st, fmt.Errorf("bybit: %w", err)
	}
	st.BybitPairs = len(bb)

	venues = map[string]map[string]domain.SpotQuote{
		"binance": bn,
		"bybit":   bb,
	}

	if !p.SkipKucoin {
		kc, err := kucoin.FetchAllSpotTickers(httpClient, p.KucoinURL)
		if err != nil {
			st.KucoinErr = err.Error()
		} else {
			st.KucoinPairs = len(kc)
			venues["kucoin"] = kc
		}
	}

	if !p.SkipOkx {
		ox, err := okx.FetchAllSpotTickers(httpClient, p.OkxURL)
		if err != nil {
			st.OkxErr = err.Error()
		} else {
			st.OkxPairs = len(ox)
			venues["okx"] = ox
		}
	}

	if len(p.DexCoinBySymbol) > 0 {
		refs := make([]defillama.CoinRef, 0, len(p.DexCoinBySymbol))
		for sym, cg := range p.DexCoinBySymbol {
			sym = strings.ToUpper(strings.TrimSpace(sym))
			cg = strings.TrimSpace(strings.ToLower(cg))
			if sym == "" || cg == "" {
				continue
			}
			refs = append(refs, defillama.CoinRef{Symbol: sym, CoingeckoID: cg})
		}
		if len(refs) > 0 {
			dex, err := defillama.FetchApproxSpotQuotes(httpClient, p.DexLlamaBase, refs, p.DexHalfSpreadBps)
			if err != nil {
				st.DexErr = err.Error()
			} else {
				st.DexPairs = len(dex)
				venues["dex"] = dex
			}
		}
	}

	st.Symbols2Plus = scanner.CountSymbolsWithMinVenues(venues, 2)

	ops = scanner.ScanMultiVenues(venues, p.MinEdgePct, p.MaxEdgePct)
	if p.SymbolFilter != nil {
		ops = scanner.FilterBySymbols(ops, p.SymbolFilter)
	}

	return venues, ops, st, nil
}

// defaultDexLlamaCoinBySymbol — если SCAN_DEX_COINS не задан, подмешиваем эти *USDT ↔ coingecko.
var defaultDexLlamaCoinBySymbol = map[string]string{
	"BTCUSDT":   "bitcoin",
	"WBTCUSDT":  "wrapped-bitcoin",
	"ETHUSDT":   "ethereum",
	"BNBUSDT":   "binancecoin",
	"SOLUSDT":   "solana",
	"XRPUSDT":   "ripple",
	"DOGEUSDT":  "dogecoin",
	"ADAUSDT":   "cardano",
	"AVAXUSDT":  "avalanche-2",
	"DOTUSDT":   "polkadot",
	"LINKUSDT":  "chainlink",
	"MATICUSDT": "matic-network",
	"LTCUSDT":   "litecoin",
	"ATOMUSDT":  "cosmos",
	"NEARUSDT":  "near",
	"APTUSDT":   "aptos",
	"ARBUSDT":   "arbitrum",
	"OPUSDT":    "optimism",
	"SUIUSDT":   "sui",
	"INJUSDT":   "injective-protocol",
	"TIAUSDT":   "celestia",
}

func parseDexCoinCSV(csv string) map[string]string {
	out := make(map[string]string)
	for _, p := range strings.Split(csv, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		kv := strings.SplitN(p, "=", 2)
		if len(kv) != 2 {
			continue
		}
		sym := strings.ToUpper(strings.TrimSpace(kv[0]))
		cg := strings.TrimSpace(strings.ToLower(kv[1]))
		if sym != "" && cg != "" {
			out[sym] = cg
		}
	}
	return out
}

func envBool01Map(env map[string]string, key string) bool {
	v := strings.ToLower(strings.TrimSpace(config.GetenvWithMap(env, key, "")))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

// LoadScanParamsFromEnv собирает ScanParams из map .env (и os.Environ уже может быть проставлен).
func LoadScanParamsFromEnv(env map[string]string) ScanParams {
	p := ScanParams{
		BinanceURL: config.GetenvWithMap(env, "BINANCE_API_BASE", "https://api.binance.com"),
		BybitURL:   config.GetenvWithMap(env, "BYBIT_API_BASE", "https://api.bybit.com"),
		KucoinURL:  config.GetenvWithMap(env, "KUCOIN_API_BASE", "https://api.kucoin.com"),
		OkxURL:     config.GetenvWithMap(env, "OKX_API_BASE", "https://www.okx.com"),
		SkipKucoin: config.GetenvWithMap(env, "SCAN_SKIP_KUCOIN", "") == "1",
		SkipOkx:    config.GetenvWithMap(env, "SCAN_SKIP_OKX", "") == "1",
	}
	if envBool01Map(env, "SCAN_DEX_LLAMA") {
		base := strings.TrimSpace(config.GetenvWithMap(env, "SCAN_DEX_LLAMA_BASE", defillama.DefaultBase))
		if base == "" {
			base = defillama.DefaultBase
		}
		p.DexLlamaBase = base
		p.DexHalfSpreadBps = 8
		if v := strings.TrimSpace(config.GetenvWithMap(env, "SCAN_DEX_HALF_SPREAD_BPS", "")); v != "" {
			if f, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64); err == nil && f >= 0 {
				p.DexHalfSpreadBps = f
			}
		}
		csv := strings.TrimSpace(config.GetenvWithMap(env, "SCAN_DEX_COINS", ""))
		if csv != "" {
			p.DexCoinBySymbol = parseDexCoinCSV(csv)
		} else {
			p.DexCoinBySymbol = maps.Clone(defaultDexLlamaCoinBySymbol)
		}
	}
	return p
}
