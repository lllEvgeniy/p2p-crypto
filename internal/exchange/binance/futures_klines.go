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

// FetchLinearKlines — USDT-M: /fapi/v1/klines (формат как у спот /api/v3/klines).
func FetchLinearKlines(client *http.Client, baseURL, symbol, interval string, limit int) ([]domain.Candle, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultFAPI
	}
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}
	u, err := url.Parse(base + "/fapi/v1/klines")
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
		return nil, fmt.Errorf("binance fapi klines HTTP %d: %s", resp.StatusCode, clip(string(body), 200))
	}

	body = bytes.TrimSpace(body)
	if len(body) == 0 {
		return nil, fmt.Errorf("binance fapi klines: пустой ответ")
	}
	if body[0] == '{' {
		var ber struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		}
		if err := json.Unmarshal(body, &ber); err == nil && ber.Code != 0 {
			return nil, fmt.Errorf("binance fapi klines API %d: %s", ber.Code, ber.Msg)
		}
	}

	var raw [][]interface{}
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("binance fapi klines JSON: %w (body=%s)", err, clip(string(body), 220))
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
