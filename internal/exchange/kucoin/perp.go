package kucoin

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"p2p-crypto/internal/domain"
)

const defaultFutBase = "https://api-futures.kucoin.com"

// ToKuCoinFutContractSymbol — BTCUSDT → BTCUSDTM для API фьючерсов.
func ToKuCoinFutContractSymbol(unified string) string {
	u := strings.ToUpper(strings.TrimSpace(unified))
	if u == "" {
		return ""
	}
	if strings.HasSuffix(u, "USDTM") {
		return u
	}
	if strings.HasSuffix(u, "USDT") {
		return u + "M"
	}
	return ""
}

// KuCoinFutToUnified — ETHUSDTM → ETHUSDT (как у Binance/Bybit linear).
func KuCoinFutToUnified(sym string) string {
	sym = strings.ToUpper(strings.TrimSpace(sym))
	if strings.HasSuffix(sym, "USDTM") {
		return strings.TrimSuffix(sym, "M")
	}
	return sym
}

// fetchContractNextFundingMs — GET /api/v1/contracts/active, поле nextFundingRateDateTime (Unix ms).
func fetchContractNextFundingMs(client *http.Client, base string) map[string]int64 {
	u := base + "/api/v1/contracts/active"
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "p2p-crypto/spread-scanner")
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK {
		return nil
	}
	var wrap struct {
		Code string `json:"code"`
		Data []struct {
			Symbol                  string  `json:"symbol"`
			NextFundingRateDateTime float64 `json:"nextFundingRateDateTime"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &wrap); err != nil {
		return nil
	}
	if wrap.Code != "" && wrap.Code != "200000" {
		return nil
	}
	out := make(map[string]int64, len(wrap.Data))
	for _, row := range wrap.Data {
		unified := KuCoinFutToUnified(row.Symbol)
		if unified == "" || row.NextFundingRateDateTime <= 0 {
			continue
		}
		out[unified] = int64(row.NextFundingRateDateTime)
	}
	return out
}

// FetchLinearPerpQuotes — GET /api/v1/allTickers (USDT-M).
func FetchLinearPerpQuotes(client *http.Client, baseURL string) (map[string]domain.PerpQuote, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultFutBase
	}
	nextBySym := fetchContractNextFundingMs(client, base)

	u := base + "/api/v1/allTickers"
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
		return nil, fmt.Errorf("kucoin fut allTickers HTTP %d: %s", resp.StatusCode, clip(string(body), 200))
	}

	var wrap struct {
		Code string          `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &wrap); err != nil {
		return nil, fmt.Errorf("kucoin fut json: %w", err)
	}
	if wrap.Code != "" && wrap.Code != "200000" {
		return nil, fmt.Errorf("kucoin fut code=%s", wrap.Code)
	}

	var rows []struct {
		Symbol       string `json:"symbol"`
		BestBidPrice string `json:"bestBidPrice"`
		BestAskPrice string `json:"bestAskPrice"`
		FundingRate  string `json:"fundingRate"`
		MarkPrice    string `json:"markPrice"`
	}
	if err := json.Unmarshal(wrap.Data, &rows); err != nil || len(rows) == 0 {
		var alt struct {
			Ticker []struct {
				Symbol       string `json:"symbol"`
				BestBidPrice string `json:"bestBidPrice"`
				BestAskPrice string `json:"bestAskPrice"`
				FundingRate  string `json:"fundingRate"`
				MarkPrice    string `json:"markPrice"`
			} `json:"ticker"`
		}
		if err2 := json.Unmarshal(wrap.Data, &alt); err2 == nil && len(alt.Ticker) > 0 {
			rows = alt.Ticker
		} else if err != nil {
			return nil, fmt.Errorf("kucoin fut allTickers data: %w", err)
		} else {
			return nil, fmt.Errorf("kucoin fut allTickers: пустой список")
		}
	}

	out := make(map[string]domain.PerpQuote, len(rows))
	for _, row := range rows {
		unified := KuCoinFutToUnified(row.Symbol)
		if unified == "" || !strings.HasSuffix(unified, "USDT") {
			continue
		}
		bid, err1 := strconv.ParseFloat(strings.TrimSpace(row.BestBidPrice), 64)
		ask, err2 := strconv.ParseFloat(strings.TrimSpace(row.BestAskPrice), 64)
		fr, _ := strconv.ParseFloat(strings.TrimSpace(row.FundingRate), 64)
		mp, _ := strconv.ParseFloat(strings.TrimSpace(row.MarkPrice), 64)
		if err1 != nil || err2 != nil || bid <= 0 || ask <= 0 {
			continue
		}
		q := domain.PerpQuote{
			Symbol: unified, Bid: bid, Ask: ask, FundingRate: fr, MarkPrice: mp,
		}
		if ms, ok := nextBySym[unified]; ok {
			q.NextFundingTimeMs = ms
		}
		out[unified] = q
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("kucoin fut: нет валидных тикеров")
	}
	return out, nil
}
