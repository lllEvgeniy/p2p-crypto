package app

import (
	"net/http"

	"p2p-crypto/internal/config"
	"p2p-crypto/internal/domain"
	"p2p-crypto/internal/scanner"
)

// PerpScanParams — USDT-M перпы.
type PerpScanParams struct {
	BinanceFAPI  string
	BybitURL     string
	KucoinFutURL string
	OkxURL       string
	SkipKucoin   bool
	SkipOkx      bool

	MinEdgePct float64
	MaxEdgePct float64

	SymbolFilter map[string]struct{}
}

// PerpScanStats — счётчики для UI/логов.
type PerpScanStats struct {
	BinancePerps int
	BybitPerps   int
	KucoinPerps  int
	OkxPerps     int
	Symbols2Plus int
	KucoinErr    string
	OkxErr       string
}

// RunPerpScan — кросс-перп + funding в котировках.
func RunPerpScan(httpClient *http.Client, p PerpScanParams) (venues map[string]map[string]domain.PerpQuote, ops []scanner.PerpCrossOpportunity, st PerpScanStats, err error) {
	venues, st, err = LoadPerpVenues(httpClient, p)
	if err != nil {
		return nil, nil, st, err
	}

	ops = scanner.ScanPerpMultiVenues(venues, p.MinEdgePct, p.MaxEdgePct)
	if p.SymbolFilter != nil {
		ops = scanner.FilterPerpBySymbols(ops, p.SymbolFilter)
	}
	return venues, ops, st, nil
}

// LoadPerpScanParamsFromEnv — базы URL и флаги из .env.
func LoadPerpScanParamsFromEnv(env map[string]string) PerpScanParams {
	return PerpScanParams{
		BinanceFAPI:  config.GetenvWithMap(env, "BINANCE_FAPI_BASE", "https://fapi.binance.com"),
		BybitURL:     config.GetenvWithMap(env, "BYBIT_API_BASE", "https://api.bybit.com"),
		KucoinFutURL: config.GetenvWithMap(env, "KUCOIN_FAPI_BASE", "https://api-futures.kucoin.com"),
		OkxURL:       config.GetenvWithMap(env, "OKX_API_BASE", "https://www.okx.com"),
		SkipKucoin:   config.GetenvWithMap(env, "SCAN_FUT_SKIP_KUCOIN", "") == "1",
		SkipOkx:      config.GetenvWithMap(env, "SCAN_FUT_SKIP_OKX", "") == "1",
	}
}
