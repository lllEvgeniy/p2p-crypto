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

const defaultBase = "https://www.okx.com"

// FetchAllSpotTickers — GET /api/v5/market/tickers?instType=SPOT.
func FetchAllSpotTickers(client *http.Client, baseURL string) (map[string]domain.SpotQuote, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultBase
	}
	u, err := url.Parse(base + "/api/v5/market/tickers")
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("instType", "SPOT")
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
		return nil, fmt.Errorf("okx spot tickers HTTP %d: %s", resp.StatusCode, clip(string(body), 220))
	}

	var wrap struct {
		Code string `json:"code"`
		Msg  string `json:"msg"`
		Data []struct {
			InstID string `json:"instId"`
			BidPx  string `json:"bidPx"`
			AskPx  string `json:"askPx"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &wrap); err != nil {
		return nil, fmt.Errorf("okx spot tickers JSON: %w", err)
	}
	if wrap.Code != "" && wrap.Code != "0" {
		return nil, fmt.Errorf("okx spot tickers code=%s msg=%s", wrap.Code, strings.TrimSpace(wrap.Msg))
	}

	out := make(map[string]domain.SpotQuote, len(wrap.Data))
	for _, row := range wrap.Data {
		sym := UnifiedFromSpotInstID(row.InstID)
		if sym == "" {
			continue
		}
		bid, _ := strconv.ParseFloat(strings.TrimSpace(row.BidPx), 64)
		ask, _ := strconv.ParseFloat(strings.TrimSpace(row.AskPx), 64)
		if bid <= 0 || ask <= 0 {
			continue
		}
		out[sym] = domain.SpotQuote{Symbol: sym, Bid: bid, Ask: ask}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("okx: нет валидных спот bid/ask")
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
