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

const defaultFAPI = "https://fapi.binance.com"

// FetchLinearPerpQuotes — USDT-M: bookTicker + premiumIndex (funding, mark).
func FetchLinearPerpQuotes(client *http.Client, baseURL string) (map[string]domain.PerpQuote, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultFAPI
	}

	bookBody, err := getBody(client, base+"/fapi/v1/ticker/bookTicker")
	if err != nil {
		return nil, fmt.Errorf("binance fapi bookTicker: %w", err)
	}
	var books []struct {
		Symbol   string `json:"symbol"`
		BidPrice string `json:"bidPrice"`
		AskPrice string `json:"askPrice"`
	}
	if err := json.Unmarshal(bookBody, &books); err != nil {
		return nil, fmt.Errorf("binance fapi bookTicker json: %w", err)
	}

	premBody, err := getBody(client, base+"/fapi/v1/premiumIndex")
	if err != nil {
		return nil, fmt.Errorf("binance fapi premiumIndex: %w", err)
	}
	var prems []struct {
		Symbol          string `json:"symbol"`
		MarkPrice       string `json:"markPrice"`
		LastFundingRate string `json:"lastFundingRate"`
		NextFundingTime int64  `json:"nextFundingTime"`
	}
	if err := json.Unmarshal(premBody, &prems); err != nil {
		return nil, fmt.Errorf("binance fapi premiumIndex json: %w", err)
	}

	fund := make(map[string]struct {
		fr, mp float64
		nft  int64
	}, len(prems))
	for _, p := range prems {
		sym := strings.ToUpper(strings.TrimSpace(p.Symbol))
		fr, _ := strconv.ParseFloat(strings.TrimSpace(p.LastFundingRate), 64)
		mp, _ := strconv.ParseFloat(strings.TrimSpace(p.MarkPrice), 64)
		fund[sym] = struct {
			fr, mp float64
			nft    int64
		}{fr, mp, p.NextFundingTime}
	}

	out := make(map[string]domain.PerpQuote, len(books))
	for _, b := range books {
		sym := strings.ToUpper(strings.TrimSpace(b.Symbol))
		if !strings.HasSuffix(sym, "USDT") {
			continue
		}
		bid, err1 := strconv.ParseFloat(strings.TrimSpace(b.BidPrice), 64)
		ask, err2 := strconv.ParseFloat(strings.TrimSpace(b.AskPrice), 64)
		if err1 != nil || err2 != nil || bid <= 0 || ask <= 0 {
			continue
		}
		q := domain.PerpQuote{Symbol: sym, Bid: bid, Ask: ask}
		if x, ok := fund[sym]; ok {
			q.FundingRate = x.fr
			q.MarkPrice = x.mp
			q.NextFundingTimeMs = x.nft
		}
		out[sym] = q
	}
	return out, nil
}

func getBody(client *http.Client, url string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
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
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, clip(string(body), 200))
	}
	return body, nil
}
