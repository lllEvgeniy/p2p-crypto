package binance

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// LinearSymbolFilters — шаг количества и мин. номинал USDT-M (из exchangeInfo).
type LinearSymbolFilters struct {
	StepSize    float64
	MinQty      float64
	MinNotional float64
}

// FetchLinearSymbolFilters — GET /fapi/v1/exchangeInfo?symbol= (без ключа).
func FetchLinearSymbolFilters(client *http.Client, baseURL, symbol string) (LinearSymbolFilters, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultFAPI
	}
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	u := base + "/fapi/v1/exchangeInfo?symbol=" + url.QueryEscape(sym)
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return LinearSymbolFilters{}, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "p2p-crypto/fcarry-trader")
	resp, err := client.Do(req)
	if err != nil {
		return LinearSymbolFilters{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return LinearSymbolFilters{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return LinearSymbolFilters{}, fmt.Errorf("exchangeInfo HTTP %d: %s", resp.StatusCode, clip(string(body), 200))
	}
	var wrap struct {
		Symbols []struct {
			Symbol  string `json:"symbol"`
			Filters []struct {
				FilterType  string `json:"filterType"`
				StepSize    string `json:"stepSize"`
				MinQty      string `json:"minQty"`
				Notional    string `json:"notional"`
				MinNotional string `json:"minNotional"`
			} `json:"filters"`
		} `json:"symbols"`
	}
	if err := json.Unmarshal(body, &wrap); err != nil {
		return LinearSymbolFilters{}, fmt.Errorf("exchangeInfo json: %w", err)
	}
	var out LinearSymbolFilters
	for _, s := range wrap.Symbols {
		if strings.ToUpper(strings.TrimSpace(s.Symbol)) != sym {
			continue
		}
		for _, f := range s.Filters {
			switch f.FilterType {
			case "LOT_SIZE":
				out.StepSize, _ = strconv.ParseFloat(strings.TrimSpace(f.StepSize), 64)
				out.MinQty, _ = strconv.ParseFloat(strings.TrimSpace(f.MinQty), 64)
			case "MIN_NOTIONAL":
				out.MinNotional, _ = strconv.ParseFloat(strings.TrimSpace(f.Notional), 64)
				if out.MinNotional <= 0 {
					out.MinNotional, _ = strconv.ParseFloat(strings.TrimSpace(f.MinNotional), 64)
				}
			}
		}
		return out, nil
	}
	return LinearSymbolFilters{}, fmt.Errorf("binance: символ %s не найден в exchangeInfo", sym)
}

// SignedLinearClient — USDT-M FAPI с ключом (торговые запросы).
type SignedLinearClient struct {
	Base   string
	Key    string
	Secret string
	Client *http.Client
}

func (c *SignedLinearClient) base() string {
	b := strings.TrimRight(strings.TrimSpace(c.Base), "/")
	if b == "" {
		return defaultFAPI
	}
	return b
}

func (c *SignedLinearClient) sign(queryWithoutSig string) string {
	mac := hmac.New(sha256.New, []byte(c.Secret))
	mac.Write([]byte(queryWithoutSig))
	return hex.EncodeToString(mac.Sum(nil))
}

func (c *SignedLinearClient) postForm(path string, params url.Values) ([]byte, error) {
	params.Set("timestamp", strconv.FormatInt(time.Now().UnixMilli(), 10))
	params.Set("recvWindow", "5000")
	qs := params.Encode()
	sig := c.sign(qs)
	bodyStr := qs + "&signature=" + sig

	u := c.base() + path
	req, err := http.NewRequest(http.MethodPost, u, strings.NewReader(bodyStr))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-MBX-APIKEY", c.Key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "p2p-crypto/fcarry-trader")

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
		return nil, fmt.Errorf("binance FAPI POST %s HTTP %d: %s", path, resp.StatusCode, clip(string(body), 400))
	}
	return body, nil
}

func (c *SignedLinearClient) getSigned(path string, params url.Values) ([]byte, error) {
	params.Set("timestamp", strconv.FormatInt(time.Now().UnixMilli(), 10))
	params.Set("recvWindow", "5000")
	qs := params.Encode()
	sig := c.sign(qs)
	u := c.base() + path + "?" + qs + "&signature=" + sig

	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-MBX-APIKEY", c.Key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "p2p-crypto/fcarry-trader")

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
		return nil, fmt.Errorf("binance FAPI GET %s HTTP %d: %s", path, resp.StatusCode, clip(string(body), 400))
	}
	return body, nil
}

func (c *SignedLinearClient) http() *http.Client {
	if c.Client != nil {
		return c.Client
	}
	return http.DefaultClient
}

// LinearPositionAmt — signed position size (+ long, − short) из positionRisk.
func (c *SignedLinearClient) LinearPositionAmt(symbol string) (float64, error) {
	params := url.Values{}
	params.Set("symbol", strings.ToUpper(strings.TrimSpace(symbol)))
	body, err := c.getSigned("/fapi/v2/positionRisk", params)
	if err != nil {
		return 0, err
	}
	var rows []struct {
		Symbol       string `json:"symbol"`
		PositionAmt  string `json:"positionAmt"`
		PositionSide string `json:"positionSide"`
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return 0, fmt.Errorf("positionRisk json: %w", err)
	}
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	var sum float64
	var found bool
	for _, r := range rows {
		if strings.ToUpper(strings.TrimSpace(r.Symbol)) != sym {
			continue
		}
		found = true
		amt, _ := strconv.ParseFloat(strings.TrimSpace(r.PositionAmt), 64)
		sum += amt // one-way: одна строка; hedge: LONG + / SHORT − в positionAmt
	}
	if !found {
		return 0, fmt.Errorf("binance: нет строки positionRisk для %s", sym)
	}
	return sum, nil
}

// PlaceLinearMarket — MARKET ордер USDT-M (one-way: BUY лонг / SELL шорт).
func (c *SignedLinearClient) PlaceLinearMarket(symbol, side string, qty string, reduceOnly bool) ([]byte, error) {
	side = strings.ToUpper(strings.TrimSpace(side))
	if side != "BUY" && side != "SELL" {
		return nil, fmt.Errorf("binance: side %q", side)
	}
	params := url.Values{}
	params.Set("symbol", strings.ToUpper(strings.TrimSpace(symbol)))
	params.Set("side", side)
	params.Set("type", "MARKET")
	params.Set("quantity", strings.TrimSpace(qty))
	if reduceOnly {
		params.Set("reduceOnly", "true")
	}
	return c.postForm("/fapi/v1/order", params)
}

// FloorQtyToStep — округление вниз к шагу (количество контракта в базовом активе).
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
