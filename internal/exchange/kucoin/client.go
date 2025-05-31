package kucoin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"p2p-crypto/internal/domain"
)

const defaultBase = "https://api.kucoin.com"

// FetchAllSpotTickers — GET /api/v1/market/allTickers (поле buy/sell = лучший bid/ask).
func FetchAllSpotTickers(client *http.Client, baseURL string) (map[string]domain.SpotQuote, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(250+attempt*250) * time.Millisecond)
		}
		m, err := fetchAllSpotTickersOnce(client, baseURL)
		if err == nil {
			return m, nil
		}
		lastErr = err
		if !isRetryableKucoinErr(err) {
			break
		}
	}
	return nil, lastErr
}

func isRetryableKucoinErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return true
	}
	var su statusRetry
	if errors.As(err, &su) {
		return true
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "connection reset") ||
		strings.Contains(s, "broken pipe") ||
		strings.Contains(s, "unexpected eof") ||
		strings.Contains(s, "eof") ||
		strings.Contains(s, "timeout exceeded") ||
		strings.Contains(s, "deadline exceeded") ||
		strings.Contains(s, "awaiting headers")
}

// statusRetry — HTTP-коды, при которых имеет смысл повторить запрос.
type statusRetry struct {
	code int
}

func (e statusRetry) Error() string {
	return fmt.Sprintf("kucoin HTTP %d (retryable)", e.code)
}

func fetchAllSpotTickersOnce(client *http.Client, baseURL string) (map[string]domain.SpotQuote, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultBase
	}
	u := base + "/api/v1/market/allTickers"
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
		switch resp.StatusCode {
		case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
			return nil, statusRetry{code: resp.StatusCode}
		}
		return nil, fmt.Errorf("kucoin HTTP %d: %s", resp.StatusCode, clip(string(body), 200))
	}

	var wrap struct {
		Code string `json:"code"`
		Data *struct {
			Ticker []struct {
				Symbol string `json:"symbol"`
				Buy    string `json:"buy"`
				Sell   string `json:"sell"`
			} `json:"ticker"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &wrap); err != nil {
		return nil, fmt.Errorf("kucoin JSON: %w", err)
	}
	if wrap.Code != "" && wrap.Code != "200000" {
		return nil, fmt.Errorf("kucoin code=%s body=%s", wrap.Code, clip(string(body), 200))
	}
	if wrap.Data == nil || len(wrap.Data.Ticker) == 0 {
		return nil, fmt.Errorf("kucoin: пустой ticker")
	}

	out := make(map[string]domain.SpotQuote, len(wrap.Data.Ticker))
	for _, row := range wrap.Data.Ticker {
		sym := normalizeKuCoinSymbol(row.Symbol)
		if sym == "" {
			continue
		}
		bid, _ := strconv.ParseFloat(strings.TrimSpace(row.Buy), 64)
		ask, _ := strconv.ParseFloat(strings.TrimSpace(row.Sell), 64)
		if bid <= 0 || ask <= 0 {
			continue
		}
		out[sym] = domain.SpotQuote{Symbol: sym, Bid: bid, Ask: ask}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("kucoin: нет валидных bid/ask")
	}
	return out, nil
}

// normalizeKuCoinSymbol: "BTC-USDT" -> "BTCUSDT" (как у Binance/Bybit).
func normalizeKuCoinSymbol(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, "-", "")
	return s
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
