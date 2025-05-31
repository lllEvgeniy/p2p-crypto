package kucoin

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

// FetchSpotKlines — type как у KuCoin: 1min, 3min, 15min, 1hour, 4hour, 1day …
func FetchSpotKlines(client *http.Client, baseURL, hyphenSymbol, typ string, limit int) ([]domain.Candle, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultBase
	}
	if limit <= 0 {
		limit = 200
	}
	if limit > 1500 {
		limit = 1500
	}
	u, err := url.Parse(base + "/api/v1/market/candles")
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("symbol", hyphenSymbol)
	q.Set("type", typ)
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
		return nil, fmt.Errorf("kucoin klines HTTP %d: %s", resp.StatusCode, clip(string(body), 200))
	}

	var wrap struct {
		Code string          `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &wrap); err != nil {
		return nil, fmt.Errorf("kucoin klines JSON: %w (body=%s)", err, clip(string(bytes.TrimSpace(body)), 220))
	}
	if wrap.Code != "" && wrap.Code != "200000" {
		return nil, fmt.Errorf("kucoin code=%s", wrap.Code)
	}

	rows, err := decodeKuCoinCandlesData(wrap.Data)
	if err != nil {
		return nil, fmt.Errorf("kucoin candles data: %w (body=%s)", err, clip(string(bytes.TrimSpace(body)), 220))
	}
	out := make([]domain.Candle, 0, len(rows))
	for _, row := range rows {
		if len(row) < 3 {
			continue
		}
		ot, ok1 := floatToInt64(row[0])
		cl, ok2 := rowToFloat(row[2])
		if !ok1 || !ok2 {
			continue
		}
		// KuCoin отдаёт время свечи в секундах; Binance/Bybit — в миллисекундах.
		if ot > 0 && ot < 1_000_000_000_000 {
			ot *= 1000
		}
		out = append(out, domain.Candle{OpenTimeMs: ot, Close: cl})
	}
	return out, nil
}

// decodeKuCoinCandlesData — поле data обычно массив свечей; иногда встречается JSON-строка с массивом внутри.
func decodeKuCoinCandlesData(raw json.RawMessage) ([][]interface{}, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return nil, fmt.Errorf("пустое поле data")
	}
	var rows [][]interface{}
	if err := json.Unmarshal(raw, &rows); err == nil && rows != nil {
		return rows, nil
	}
	var inner string
	if err := json.Unmarshal(raw, &inner); err == nil && strings.TrimSpace(inner) != "" {
		inner = strings.TrimSpace(inner)
		if err := json.Unmarshal([]byte(inner), &rows); err == nil && rows != nil {
			return rows, nil
		}
	}
	first := string(raw)
	if len(first) > 120 {
		first = first[:120] + "…"
	}
	return nil, fmt.Errorf("не массив свечей: %s", first)
}

func floatToInt64(v interface{}) (int64, bool) {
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

func rowToFloat(v interface{}) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(x), ",", "."), 64)
		return f, err == nil
	default:
		return 0, false
	}
}
