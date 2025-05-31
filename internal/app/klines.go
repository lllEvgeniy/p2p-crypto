package app

import (
	"fmt"
	"net/http"
	"strings"

	"p2p-crypto/internal/domain"
	"p2p-crypto/internal/exchange/binance"
	"p2p-crypto/internal/exchange/bybit"
	"p2p-crypto/internal/exchange/defillama"
	"p2p-crypto/internal/exchange/kucoin"
	"p2p-crypto/internal/exchange/okx"
)

// FetchKlinesForVenue — исторические close по площадке (spot).
func FetchKlinesForVenue(client *http.Client, p ScanParams, venue, symbol, uiInterval string) ([]domain.Candle, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	switch venue {
	case "dex":
		if len(p.DexCoinBySymbol) == 0 {
			return nil, fmt.Errorf("dex: выключено (нет SCAN_DEX_LLAMA)")
		}
		cg, ok := p.DexCoinBySymbol[sym]
		if !ok || strings.TrimSpace(cg) == "" {
			return nil, fmt.Errorf("dex: нет coingecko id для %q — добавьте пару в SCAN_DEX_COINS", sym)
		}
		period, err := ResolveLlamaChartPeriod(uiInterval)
		if err != nil {
			return nil, err
		}
		return defillama.FetchChartCandles(client, p.DexLlamaBase, cg, period, 200)
	default:
	}

	binI, bybI, kucI, okxBar, err := ResolveKlineParams(uiInterval)
	if err != nil {
		return nil, err
	}
	switch venue {
	case "binance":
		return binance.FetchSpotKlines(client, p.BinanceURL, sym, binI, 200)
	case "bybit":
		return bybit.FetchSpotKlines(client, p.BybitURL, sym, bybI, 200)
	case "kucoin":
		h := kucoin.ToKuCoinMarketSymbol(sym)
		if h == "" {
			return nil, fmt.Errorf("kucoin: не разобрать символ %q", sym)
		}
		return kucoin.FetchSpotKlines(client, p.KucoinURL, h, kucI, 200)
	case "okx":
		inst := okx.ToSpotInstID(sym)
		if inst == "" {
			return nil, fmt.Errorf("okx: не разобрать символ %q (нужен *USDT)", sym)
		}
		return okx.FetchCandles(client, p.OkxURL, inst, okxBar, 200)
	default:
		return nil, fmt.Errorf("неизвестная площадка: %q", venue)
	}
}
