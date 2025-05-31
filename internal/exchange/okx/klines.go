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

func cellToInt64(v interface{}) (int64, bool) {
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

func cellToFloat(v interface{}) (float64, bool) {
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

// FetchCandles — GET /api/v5/market/candles (spot instId BASE-USDT или SWAP BTC-USDT-SWAP).
func FetchCandles(client *http.Client, baseURL, instID, bar string, limit int) ([]domain.Candle, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultBase
	}
	if limit <= 0 {
		limit = 200
	}
	if limit > 300 {
		limit = 300
	}
	u, err := url.Parse(base + "/api/v5/market/candles")
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("instId", strings.TrimSpace(instID))
	q.Set("bar", strings.TrimSpace(bar))
	q.Set("limit", strconv.Itoa(limit))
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
		return nil, fmt.Errorf("okx candles HTTP %d: %s", resp.StatusCode, clip(string(body), 220))
	}

	var wrap struct {
		Code string            `json:"code"`
		Msg  string            `json:"msg"`
		Data []json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &wrap); err != nil {
		return nil, fmt.Errorf("okx candles JSON: %w", err)
	}
	if wrap.Code != "" && wrap.Code != "0" {
		return nil, fmt.Errorf("okx candles code=%s msg=%s", wrap.Code, strings.TrimSpace(wrap.Msg))
	}

	out := make([]domain.Candle, 0, len(wrap.Data))
	for _, raw := range wrap.Data {
		var row []interface{}
		if err := json.Unmarshal(raw, &row); err != nil || len(row) < 5 {
			continue
		}
		ts, ok1 := cellToInt64(row[0])
		cl, ok2 := cellToFloat(row[4])
		if !ok1 || !ok2 || ts <= 0 || cl <= 0 {
			continue
		}
		out = append(out, domain.Candle{OpenTimeMs: ts, Close: cl})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("okx candles: пусто после разбора")
	}
	return out, nil
}
