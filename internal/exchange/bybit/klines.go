package bybit

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"p2p-crypto/internal/domain"
)

// FetchSpotKlines — interval в минутах/D/W/M как в Bybit v5: 1,3,5,15,30,60,120,240,360,720,D,W,M
func FetchSpotKlines(client *http.Client, baseURL, symbol, interval string, limit int) ([]domain.Candle, error) {
	return fetchV5Klines(client, baseURL, "spot", symbol, interval, limit)
}

// FetchLinearKlines — USDT-M linear, те же interval.
func FetchLinearKlines(client *http.Client, baseURL, symbol, interval string, limit int) ([]domain.Candle, error) {
	return fetchV5Klines(client, baseURL, "linear", symbol, interval, limit)
}

func fetchV5Klines(client *http.Client, baseURL, category, symbol, interval string, limit int) ([]domain.Candle, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = "https://api.bybit.com"
	}
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}
	u, err := url.Parse(base + "/v5/market/kline")
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("category", category)
	q.Set("symbol", strings.ToUpper(strings.TrimSpace(symbol)))
	q.Set("interval", interval)
	q.Set("limit", strconv.Itoa(limit))
	u.RawQuery = q.Encode()

	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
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
		return nil, fmt.Errorf("bybit klines HTTP %d: %s", resp.StatusCode, clip(string(body), 220))
	}
	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return nil, fmt.Errorf("bybit klines: пустой ответ")
	}

	var wrap struct {
		RetCode int `json:"retCode"`
		RetMsg  string
		Result  struct {
			List []json.RawMessage `json:"list"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &wrap); err != nil {
		return nil, fmt.Errorf("bybit klines JSON: %w (body=%s)", err, clip(string(body), 220))
	}
	if wrap.RetCode != 0 {
		return nil, fmt.Errorf("bybit klines %d: %s", wrap.RetCode, wrap.RetMsg)
	}

	out := make([]domain.Candle, 0, len(wrap.Result.List))
	for _, raw := range wrap.Result.List {
		var (
			openTime string
			closeVal string
		)

		var obj struct {
			Start string `json:"start"`
			Close string `json:"close"`
		}
		if err := json.Unmarshal(raw, &obj); err == nil && (obj.Start != "" || obj.Close != "") {
			openTime = obj.Start
			closeVal = obj.Close
		} else {
			var arr []string
			if err := json.Unmarshal(raw, &arr); err != nil || len(arr) < 5 {
				continue
			}
			openTime = arr[0]
			closeVal = arr[4]
		}

		ot, err1 := strconv.ParseInt(strings.TrimSpace(openTime), 10, 64)
		cl, err2 := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(closeVal), ",", "."), 64)
		if err1 != nil || err2 != nil || ot == 0 {
			continue
		}
		out = append(out, domain.Candle{OpenTimeMs: ot, Close: cl})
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
