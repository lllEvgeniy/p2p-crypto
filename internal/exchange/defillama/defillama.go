// Package defillama — котировки и график через публичный API DefiLlama (coins.llama.fi).
// Используется как опциональная «DEX»-площадка: mid price (в основном USD) + синтетический bid/ask.
// Для сравнения с *USDT на CEX для крупных активов USD ≈ USDT; это индикатор, не исполняемый ордербук DEX.
package defillama

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"

	"p2p-crypto/internal/domain"
)

const DefaultBase = "https://coins.llama.fi"

// CoinRef — пара *USDT (как на CEX) → id CoinGecko для префикса coingecko: в API.
type CoinRef struct {
	Symbol      string
	CoingeckoID string
}

func coinKey(cgid string) string {
	return "coingecko:" + strings.TrimSpace(strings.ToLower(cgid))
}

type pricesCurrentResp struct {
	Coins map[string]struct {
		Price float64 `json:"price"`
	} `json:"coins"`
}

// FetchApproxSpotQuotes — текущие цены; bid/ask вокруг mid с полушириной totalSpreadBps (вся полоса в базисных пунктах).
func FetchApproxSpotQuotes(client *http.Client, baseURL string, refs []CoinRef, totalSpreadBps float64) (map[string]domain.SpotQuote, error) {
	if len(refs) == 0 {
		return map[string]domain.SpotQuote{}, nil
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = DefaultBase
	}
	var keys []string
	for _, r := range refs {
		keys = append(keys, coinKey(r.CoingeckoID))
	}
	u := base + "/prices/current/" + strings.Join(keys, ",")
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "p2p-crypto/spread-scanner")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("defillama prices HTTP %d: %s", resp.StatusCode, clip(string(body), 200))
	}
	var pr pricesCurrentResp
	if err := json.Unmarshal(body, &pr); err != nil {
		return nil, fmt.Errorf("defillama prices JSON: %w", err)
	}
	if pr.Coins == nil {
		return nil, fmt.Errorf("defillama: пустой ответ coins")
	}
	half := totalSpreadBps / 2.0 / 10000.0
	if half < 0 {
		half = 0
	}
	out := make(map[string]domain.SpotQuote, len(refs))
	for _, r := range refs {
		sym := strings.ToUpper(strings.TrimSpace(r.Symbol))
		if sym == "" {
			continue
		}
		k := coinKey(r.CoingeckoID)
		row, ok := pr.Coins[k]
		if !ok || row.Price <= 0 {
			continue
		}
		p := row.Price
		// Цена Llama — ориентир в USD; USDT-пары на CEX для мажора ≈ тот же числовой уровень.
		bid := p * (1.0 - half)
		ask := p * (1.0 + half)
		if bid <= 0 || ask <= 0 || ask <= bid {
			continue
		}
		out[sym] = domain.SpotQuote{Symbol: sym, Bid: bid, Ask: ask}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("defillama: ни одной цены из %d запросов", len(refs))
	}
	return out, nil
}

type chartResp struct {
	Coins map[string]struct {
		Prices []struct {
			Timestamp int64   `json:"timestamp"`
			Price     float64 `json:"price"`
		} `json:"prices"`
	} `json:"coins"`
}

// FetchChartCandles — исторические точки close (цена Llama) для графика.
func FetchChartCandles(client *http.Client, baseURL, coingeckoID, period string, span int) ([]domain.Candle, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = DefaultBase
	}
	if span < 2 {
		span = 50
	}
	if span > 500 {
		span = 500
	}
	key := coinKey(coingeckoID)
	u := fmt.Sprintf("%s/chart/%s?period=%s&span=%d", base, key, period, span)
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "p2p-crypto/spread-scanner")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("defillama chart HTTP %d: %s", resp.StatusCode, clip(string(body), 200))
	}
	var cr chartResp
	if err := json.Unmarshal(body, &cr); err != nil {
		return nil, fmt.Errorf("defillama chart JSON: %w", err)
	}
	bucket, ok := cr.Coins[key]
	if !ok || len(bucket.Prices) == 0 {
		return nil, fmt.Errorf("defillama chart: нет данных для %s", key)
	}
	barMs := periodBarMs(period)
	pts := append([]struct {
		Timestamp int64   `json:"timestamp"`
		Price     float64 `json:"price"`
	}{}, bucket.Prices...)
	return snapLlamaPricesToCEXCandles(pts, barMs)
}

// periodBarMs — длина одной свечи в мс (как у Binance spot klines для тех же interval).
func periodBarMs(period string) int64 {
	switch strings.TrimSpace(period) {
	case "5m":
		return 5 * 60 * 1000
	case "15m":
		return 15 * 60 * 1000
	case "1h":
		return 60 * 60 * 1000
	case "4h":
		return 4 * 60 * 60 * 1000
	case "1d":
		return 24 * 60 * 60 * 1000
	default:
		return 60 * 60 * 1000
	}
}

// snapLlamaPricesToCEXCandles — Llama даёт нерегулярные timestamp'ы; для совпадения с Binance/Bybit/…
// приводим к времени открытия бара (floor по длине интервала). Несколько точек в одном баре: берём последнюю как close.
func snapLlamaPricesToCEXCandles(prices []struct {
	Timestamp int64   `json:"timestamp"`
	Price     float64 `json:"price"`
}, barMs int64) ([]domain.Candle, error) {
	if barMs <= 0 {
		barMs = 60 * 60 * 1000
	}
	if len(prices) == 0 {
		return nil, fmt.Errorf("defillama chart: пустой ряд цен")
	}
	sort.Slice(prices, func(i, j int) bool { return prices[i].Timestamp < prices[j].Timestamp })
	buck := make(map[int64]float64)
	for _, pt := range prices {
		if pt.Timestamp <= 0 || pt.Price <= 0 {
			continue
		}
		ms := pt.Timestamp * 1000
		openMs := (ms / barMs) * barMs
		buck[openMs] = pt.Price
	}
	if len(buck) == 0 {
		return nil, fmt.Errorf("defillama chart: после выравнивания пусто")
	}
	keys := make([]int64, 0, len(buck))
	for k := range buck {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	out := make([]domain.Candle, 0, len(keys))
	for _, k := range keys {
		out = append(out, domain.Candle{OpenTimeMs: k, Close: buck[k]})
	}
	return out, nil
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
