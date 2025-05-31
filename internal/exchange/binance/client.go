package binance

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"p2p-crypto/internal/domain"
)

const defaultBase = "https://api.binance.com"

// FetchAllSpotBookTickers — GET /api/v3/ticker/bookTicker без symbol → все пары.
func FetchAllSpotBookTickers(client *http.Client, baseURL string) (map[string]domain.SpotQuote, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultBase
	}
	u := base + "/api/v3/ticker/bookTicker"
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
		return nil, fmt.Errorf("binance HTTP %d: %s", resp.StatusCode, clip(string(body), 200))
	}

	var rows []struct {
		Symbol string `json:"symbol"`
		Bid    string `json:"bidPrice"`
		Ask    string `json:"askPrice"`
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("binance JSON: %w", err)
	}

	out := make(map[string]domain.SpotQuote, len(rows))
	for _, r := range rows {
		sym := strings.ToUpper(strings.TrimSpace(r.Symbol))
		if sym == "" {
			continue
		}
		bid, _ := strconv.ParseFloat(strings.TrimSpace(r.Bid), 64)
		ask, _ := strconv.ParseFloat(strings.TrimSpace(r.Ask), 64)
		if bid <= 0 || ask <= 0 {
			continue
		}
		out[sym] = domain.SpotQuote{Symbol: sym, Bid: bid, Ask: ask}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("binance: пустой список котировок")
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
