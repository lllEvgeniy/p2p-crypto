package bybit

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

// FetchAllSpotTickers — GET /v5/market/tickers?category=spot (без symbol).
func FetchAllSpotTickers(client *http.Client, baseURL string) (map[string]domain.SpotQuote, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = "https://api.bybit.com"
	}
	u, err := url.Parse(base + "/v5/market/tickers")
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("category", "spot")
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

	var wrap struct {
		RetCode int    `json:"retCode"`
		RetMsg  string `json:"retMsg"`
		Result  struct {
			List []struct {
				Symbol string `json:"symbol"`
				Bid1   string `json:"bid1Price"`
				Ask1   string `json:"ask1Price"`
			} `json:"list"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &wrap); err != nil {
		return nil, fmt.Errorf("bybit JSON: %w", err)
	}
	if wrap.RetCode != 0 {
		return nil, fmt.Errorf("bybit %d: %s", wrap.RetCode, wrap.RetMsg)
	}

	out := make(map[string]domain.SpotQuote, len(wrap.Result.List))
	for _, row := range wrap.Result.List {
		sym := strings.ToUpper(strings.TrimSpace(row.Symbol))
		if sym == "" {
			continue
		}
		bid, _ := strconv.ParseFloat(strings.TrimSpace(row.Bid1), 64)
		ask, _ := strconv.ParseFloat(strings.TrimSpace(row.Ask1), 64)
		if bid <= 0 || ask <= 0 {
			continue
		}
		out[sym] = domain.SpotQuote{Symbol: sym, Bid: bid, Ask: ask}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("bybit: пустой список спот-тикеров")
	}
	return out, nil
}
