package bybit

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// LinearInstrumentLot — qtyStep / minOrderQty (v5 instruments-info).
type LinearInstrumentLot struct {
	QtyStep     float64
	MinOrderQty float64
}

// FetchLinearInstrumentLot — GET /v5/market/instruments-info?category=linear&symbol=.
func FetchLinearInstrumentLot(client *http.Client, baseURL, symbol string) (LinearInstrumentLot, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = "https://api.bybit.com"
	}
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	u := base + "/v5/market/instruments-info?category=linear&symbol=" + url.QueryEscape(sym)
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return LinearInstrumentLot{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "p2p-crypto/fcarry-trader")
	resp, err := client.Do(req)
	if err != nil {
		return LinearInstrumentLot{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return LinearInstrumentLot{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return LinearInstrumentLot{}, fmt.Errorf("instruments-info HTTP %d: %s", resp.StatusCode, clip(string(body), 200))
	}
	var wrap struct {
		RetCode int `json:"retCode"`
		RetMsg  string
		Result  struct {
			List []struct {
				Symbol         string `json:"symbol"`
				LotSizeFilter  struct {
					QtyStep     string `json:"qtyStep"`
					MinOrderQty string `json:"minOrderQty"`
				} `json:"lotSizeFilter"`
			} `json:"list"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &wrap); err != nil {
		return LinearInstrumentLot{}, fmt.Errorf("instruments json: %w", err)
	}
	if wrap.RetCode != 0 {
		return LinearInstrumentLot{}, fmt.Errorf("bybit instruments %d: %s", wrap.RetCode, wrap.RetMsg)
	}
	for _, row := range wrap.Result.List {
		if strings.ToUpper(strings.TrimSpace(row.Symbol)) != sym {
			continue
		}
		step, _ := strconv.ParseFloat(strings.TrimSpace(row.LotSizeFilter.QtyStep), 64)
		minQ, _ := strconv.ParseFloat(strings.TrimSpace(row.LotSizeFilter.MinOrderQty), 64)
		return LinearInstrumentLot{QtyStep: step, MinOrderQty: minQ}, nil
	}
	return LinearInstrumentLot{}, fmt.Errorf("bybit: символ %s не найден в instruments-info", sym)
}

// SignedV5Client — приватный REST v5.
type SignedV5Client struct {
	Base   string
	Key    string
	Secret string
	Client *http.Client
}

func (c *SignedV5Client) base() string {
	b := strings.TrimRight(strings.TrimSpace(c.Base), "/")
	if b == "" {
		return "https://api.bybit.com"
	}
	return b
}

func (c *SignedV5Client) http() *http.Client {
	if c.Client != nil {
		return c.Client
	}
	return http.DefaultClient
}

func (c *SignedV5Client) signV5(payload string) string {
	mac := hmac.New(sha256.New, []byte(c.Secret))
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// PlaceLinearMarket — orderType=Market, positionIdx=0 (one-way).
func (c *SignedV5Client) PlaceLinearMarket(symbol, side string, qty string, reduceOnly bool) ([]byte, error) {
	side = strings.TrimSpace(side)
	if side != "Buy" && side != "Sell" {
		return nil, fmt.Errorf("bybit: side %q (нужно Buy или Sell)", side)
	}
	bodyObj := map[string]any{
		"category":    "linear",
		"symbol":      strings.ToUpper(strings.TrimSpace(symbol)),
		"side":        side,
		"orderType":   "Market",
		"qty":         strings.TrimSpace(qty),
		"positionIdx": 0,
	}
	if reduceOnly {
		bodyObj["reduceOnly"] = true
	}
	raw, err := json.Marshal(bodyObj)
	if err != nil {
		return nil, err
	}
	ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
	recv := "5000"
	pre := ts + c.Key + recv + string(raw)
	sig := c.signV5(pre)

	u := c.base() + "/v5/order/create"
	req, err := http.NewRequest(http.MethodPost, u, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-BAPI-API-KEY", c.Key)
	req.Header.Set("X-BAPI-TIMESTAMP", ts)
	req.Header.Set("X-BAPI-RECV-WINDOW", recv)
	req.Header.Set("X-BAPI-SIGN", sig)
	req.Header.Set("Accept", "application/json")

	resp, err := c.http().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("bybit order HTTP %d: %s", resp.StatusCode, clip(string(body), 400))
	}
	var wrap struct {
		RetCode int    `json:"retCode"`
		RetMsg  string `json:"retMsg"`
	}
	_ = json.Unmarshal(body, &wrap)
	if wrap.RetCode != 0 {
		return body, fmt.Errorf("bybit order retCode %d: %s", wrap.RetCode, wrap.RetMsg)
	}
	return body, nil
}

// LinearSignedPositionQty — signed size в базовом активе (+ long, − short) для one-way берём первую ненулевую side.
func (c *SignedV5Client) LinearSignedPositionQty(symbol string) (float64, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	params := map[string]string{
		"category": "linear",
		"symbol":   sym,
	}
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, k+"="+params[k])
	}
	qstr := strings.Join(parts, "&")

	ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
	recv := "5000"
	pre := ts + c.Key + recv + qstr
	sig := c.signV5(pre)

	u := c.base() + "/v5/position/list?" + qstr
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("X-BAPI-API-KEY", c.Key)
	req.Header.Set("X-BAPI-TIMESTAMP", ts)
	req.Header.Set("X-BAPI-RECV-WINDOW", recv)
	req.Header.Set("X-BAPI-SIGN", sig)

	resp, err := c.http().Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, err
	}
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("bybit position HTTP %d: %s", resp.StatusCode, clip(string(body), 400))
	}
	var wrap struct {
		RetCode int `json:"retCode"`
		RetMsg  string
		Result  struct {
			List []struct {
				Side string `json:"side"`
				Size string `json:"size"`
			} `json:"list"`
		} `json:"result"`
	}
	if err := json.Unmarshal(body, &wrap); err != nil {
		return 0, fmt.Errorf("position json: %w", err)
	}
	if wrap.RetCode != 0 {
		return 0, fmt.Errorf("bybit position retCode %d: %s", wrap.RetCode, wrap.RetMsg)
	}
	for _, row := range wrap.Result.List {
		sz, err := strconv.ParseFloat(strings.TrimSpace(row.Size), 64)
		if err != nil || sz == 0 {
			continue
		}
		side := strings.TrimSpace(row.Side)
		if strings.EqualFold(side, "Sell") {
			return -sz, nil
		}
		return sz, nil
	}
	return 0, nil
}

// FloorQtyToStep — округление вниз к qtyStep.
func FloorQtyToStep(qty, step, minQty float64) float64 {
	if step <= 0 || qty <= 0 {
		return 0
	}
	n := math.Floor(qty/step + 1e-12)
	q := n * step
	if minQty > 0 && q < minQty {
		return 0
	}
	return q
}
