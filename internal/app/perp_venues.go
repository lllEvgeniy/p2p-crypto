package app

import (
	"fmt"
	"net/http"

	"p2p-crypto/internal/domain"
	"p2p-crypto/internal/exchange/binance"
	"p2p-crypto/internal/exchange/bybit"
	"p2p-crypto/internal/exchange/kucoin"
	"p2p-crypto/internal/exchange/okx"
	"p2p-crypto/internal/scanner"
)

// LoadPerpVenues — Binance/Bybit обязательны; KuCoin/OKX опциональны (ошибки в st).
func LoadPerpVenues(httpClient *http.Client, p PerpScanParams) (venues map[string]map[string]domain.PerpQuote, st PerpScanStats, err error) {
	bn, err := binance.FetchLinearPerpQuotes(httpClient, p.BinanceFAPI)
	if err != nil {
		return nil, st, fmt.Errorf("binance perp: %w", err)
	}
	st.BinancePerps = len(bn)

	bb, err := bybit.FetchLinearPerpQuotes(httpClient, p.BybitURL)
	if err != nil {
		return nil, st, fmt.Errorf("bybit perp: %w", err)
	}
	st.BybitPerps = len(bb)

	venues = map[string]map[string]domain.PerpQuote{
		"binance": bn,
		"bybit":   bb,
	}

	if !p.SkipKucoin {
		kc, err := kucoin.FetchLinearPerpQuotes(httpClient, p.KucoinFutURL)
		if err != nil {
			st.KucoinErr = err.Error()
		} else {
			st.KucoinPerps = len(kc)
			venues["kucoin"] = kc
		}
	}

	if !p.SkipOkx {
		ox, err := okx.FetchLinearPerpQuotes(httpClient, p.OkxURL)
		if err != nil {
			st.OkxErr = err.Error()
		} else {
			st.OkxPerps = len(ox)
			venues["okx"] = ox
		}
	}

	st.Symbols2Plus = scanner.CountPerpSymbolsWithMinVenues(venues, 2)
	return venues, st, nil
}
