package bybit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"p2p-crypto/internal/domain"
)

// FetchLinearPerpQuotes — USDT linear: v5 market/tickers category=linear.
func FetchLinearPerpQuotes(client *http.Client, baseURL string) (map[string]domain.PerpQuote, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = "https://api.bybit.com"
	}
	u := base + "/v5/market/tickers?category=linear"
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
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
		return nil, fmt.Errorf("bybit linear tickers HTTP %d: %s", resp.StatusCode, clip(string(body), 220))
	}
	body = bytes.TrimSpace(body)

	var wrap struct {
		RetCode int `json:"retCode"`
		RetMsg  string
		Result  struct {
			List []struct {
				Symbol          string `json:"symbol"`
				Bid1Price       string `json:"bid1Price"`
				Ask1Price       string `json:"ask1Price"`
				FundingRate     string `json:"fundingRate"`
				MarkPrice       string `json:"markPrice"`
				NextFundingTime string `json:"nextFundingTime"`
			} `json:"list"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &wrap); err != nil {
		return nil, fmt.Errorf("bybit linear json: %w", err)
	}
	if wrap.RetCode != 0 {
		return nil, fmt.Errorf("bybit linear %d: %s", wrap.RetCode, wrap.RetMsg)
	}

	out := make(map[string]domain.PerpQuote, len(wrap.Result.List))
	for _, row := range wrap.Result.List {
		sym := strings.ToUpper(strings.TrimSpace(row.Symbol))
		if !strings.HasSuffix(sym, "USDT") {
			continue
		}
		bid, err1 := strconv.ParseFloat(strings.TrimSpace(row.Bid1Price), 64)
		ask, err2 := strconv.ParseFloat(strings.TrimSpace(row.Ask1Price), 64)
		fr, _ := strconv.ParseFloat(strings.TrimSpace(row.FundingRate), 64)
		mp, _ := strconv.ParseFloat(strings.TrimSpace(row.MarkPrice), 64)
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
	return out, nil
}
