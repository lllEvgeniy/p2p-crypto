package okx

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"p2p-crypto/internal/domain"
)

// FetchLinearPerpQuotes — SWAP USDT-M: /api/v5/market/tickers?instType=SWAP.
func FetchLinearPerpQuotes(client *http.Client, baseURL string) (map[string]domain.PerpQuote, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultBase
	}
	u, err := url.Parse(base + "/api/v5/market/tickers")
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("instType", "SWAP")
	u.RawQuery = q.Encode()

	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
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
		return nil, fmt.Errorf("okx swap tickers HTTP %d: %s", resp.StatusCode, clip(string(body), 220))
	}

	var wrap struct {
		Code string `json:"code"`
		Msg  string `json:"msg"`
		Data []struct {
			InstID          string `json:"instId"`
			BidPx           string `json:"bidPx"`
			AskPx           string `json:"askPx"`
			FundingRate     string `json:"fundingRate"`
			MarkPx          string `json:"markPx"`
			NextFundingTime string `json:"nextFundingTime"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &wrap); err != nil {
		return nil, fmt.Errorf("okx swap tickers JSON: %w", err)
	}
	if wrap.Code != "" && wrap.Code != "0" {
		return nil, fmt.Errorf("okx swap tickers code=%s msg=%s", wrap.Code, strings.TrimSpace(wrap.Msg))
	}

	out := make(map[string]domain.PerpQuote, len(wrap.Data))
	for _, row := range wrap.Data {
		if !strings.HasSuffix(strings.ToUpper(row.InstID), "-USDT-SWAP") {
			continue
		}
		sym := UnifiedFromSwapInstID(row.InstID)
		if sym == "" || !strings.HasSuffix(sym, "USDT") {
			continue
		}
		bid, err1 := strconv.ParseFloat(strings.TrimSpace(row.BidPx), 64)
		ask, err2 := strconv.ParseFloat(strings.TrimSpace(row.AskPx), 64)
		fr, _ := strconv.ParseFloat(strings.TrimSpace(row.FundingRate), 64)
		mp, _ := strconv.ParseFloat(strings.TrimSpace(row.MarkPx), 64)
		var nft int64
		if row.NextFundingTime != "" {
			nft, _ = strconv.ParseInt(strings.TrimSpace(row.NextFundingTime), 10, 64)
		}
		if err1 != nil || err2 != nil || bid <= 0 || ask <= 0 {
			continue
		}
		out[sym] = domain.PerpQuote{
			Symbol: sym, Bid: bid, Ask: ask, FundingRate: fr, MarkPrice: mp,
			NextFundingTimeMs: nft,
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("okx swap: нет валидных USDT-SWAP тикеров")
	}
	return out, nil
}
