package app

import (
	"fmt"
	"net/http"
	"strings"

	"p2p-crypto/internal/domain"
	"p2p-crypto/internal/exchange/binance"
	"p2p-crypto/internal/exchange/bybit"
	"p2p-crypto/internal/exchange/kucoin"
	"p2p-crypto/internal/exchange/okx"
)

// FetchPerpKlinesForVenue — исторические close USDT-M перпа по площадке.
func FetchPerpKlinesForVenue(client *http.Client, p PerpScanParams, venue, symbol, uiInterval string) ([]domain.Candle, error) {
	binI, bybI, kucTyp, okxBar, err := ResolveKlineParams(uiInterval)
	if err != nil {
		return nil, err
	}
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	switch venue {
	case "binance":
		return binance.FetchLinearKlines(client, p.BinanceFAPI, sym, binI, 200)
	case "bybit":
		return bybit.FetchLinearKlines(client, p.BybitURL, sym, bybI, 200)
	case "kucoin":
		cs := kucoin.ToKuCoinFutContractSymbol(sym)
		if cs == "" {
			return nil, fmt.Errorf("kucoin fut: не разобрать символ %q", sym)
		}
		gm, err := kucoin.FutGranularityMinutes(kucTyp)
		if err != nil {
			return nil, err
		}
		return kucoin.FetchFutKlines(client, p.KucoinFutURL, cs, gm, 200)
	case "okx":
		inst := okx.ToSwapInstID(sym)
		if inst == "" {
			return nil, fmt.Errorf("okx swap: не разобрать символ %q", sym)
		}
		return okx.FetchCandles(client, p.OkxURL, inst, okxBar, 200)
	default:
		return nil, fmt.Errorf("неизвестная площадка: %q", venue)
	}
}
