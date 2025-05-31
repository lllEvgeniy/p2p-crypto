package binance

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

// FetchSpotKlines — interval как у Binance: 1m, 5m, 15m, 1h, 4h, 1d …
func FetchSpotKlines(client *http.Client, baseURL, symbol, interval string, limit int) ([]domain.Candle, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultBase
	}
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}
	u, err := url.Parse(base + "/api/v3/klines")
	if err != nil {
		return nil, err
	}
	q := u.Query()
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
		return nil, fmt.Errorf("binance klines HTTP %d: %s", resp.StatusCode, clip(string(body), 200))
	}

	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return nil, fmt.Errorf("binance klines: пустой ответ")
	}
	if body[0] == '{' {
		var ber struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		if err := json.Unmarshal(body, &ber); err == nil && ber.Code != 0 {
			return nil, fmt.Errorf("binance klines API %d: %s", ber.Code, ber.Msg)
		}
	}

	var raw [][]interface{}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("binance klines JSON: %w (body=%s)", err, clip(string(body), 220))
	}
	out := make([]domain.Candle, 0, len(raw))
	for _, row := range raw {
		if len(row) < 5 {
			continue
		}
		ot, ok1 := toInt64(row[0])
		cl, ok2 := toFloat(row[4])
		if !ok1 || !ok2 || ot == 0 {
			continue
		}
		out = append(out, domain.Candle{OpenTimeMs: ot, Close: cl})
	}
	return out, nil
}

func toInt64(v interface{}) (int64, bool) {
	switch x := v.(type) {
	case float64:
		return int64(x), true
	case string:
		i, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64)
		return i, err == nil
	default:
		return 0, false
	}
}

func toFloat(v interface{}) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	default:
		return 0, false
	}
}
