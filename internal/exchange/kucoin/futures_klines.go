package kucoin

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"p2p-crypto/internal/domain"
)

// FetchFutKlines — GET /api/v1/kline/query (granularity в минутах: 5,15,60,240,1440 …).
func FetchFutKlines(client *http.Client, baseURL, contractSymbol string, granularityMin int, limit int) ([]domain.Candle, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultFutBase
	}
	if limit <= 0 {
		limit = 200
	}
	if limit > 500 {
		limit = 500
	}
	now := time.Now().UnixMilli()
	span := int64(granularityMin) * 60 * 1000 * int64(limit)
	from := now - span
	if from < 0 {
		from = 0
	}

	u, err := url.Parse(base + "/api/v1/kline/query")
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("symbol", strings.ToUpper(strings.TrimSpace(contractSymbol)))
	q.Set("granularity", strconv.Itoa(granularityMin))
	q.Set("from", strconv.FormatInt(from, 10))
	q.Set("to", strconv.FormatInt(now, 10))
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
		return nil, fmt.Errorf("kucoin fut klines HTTP %d: %s", resp.StatusCode, clip(string(body), 200))
	}

	var wrap struct {
		Code string          `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &wrap); err != nil {
		return nil, fmt.Errorf("kucoin fut klines json: %w", err)
	}
	if wrap.Code != "" && wrap.Code != "200000" {
		return nil, fmt.Errorf("kucoin fut klines code=%s", wrap.Code)
	}

	rows, err := decodeKuCoinCandlesData(wrap.Data)
	if err != nil {
		return nil, fmt.Errorf("kucoin fut klines data: %w", err)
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
		if ot > 0 && ot < 1_000_000_000_000 {
			ot *= 1000
		}
		out = append(out, domain.Candle{OpenTimeMs: ot, Close: cl})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("kucoin fut klines: пусто после разбора")
	}
	return out, nil
}

// FutGranularityMinutes — из spot-строки type (15min, 1hour …) в минуты для futures API.
func FutGranularityMinutes(kucoinSpotType string) (int, error) {
	switch kucoinSpotType {
	case "1min":
		return 1, nil
	case "3min":
		return 3, nil
	case "5min":
		return 5, nil
	case "15min":
		return 15, nil
	case "30min":
		return 30, nil
	case "1hour":
		return 60, nil
	case "2hour":
		return 120, nil
	case "4hour":
		return 240, nil
	case "8hour":
		return 480, nil
	case "12hour":
		return 720, nil
	case "1day":
		return 1440, nil
	case "1week":
		return 10080, nil
	default:
		return 0, fmt.Errorf("kucoin fut: неизвестный type %q", kucoinSpotType)
	}
}
