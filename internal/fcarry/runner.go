package fcarry

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"time"

	"p2p-crypto/internal/app"
	"p2p-crypto/internal/domain"
	"p2p-crypto/internal/exchange/binance"
	bybitex "p2p-crypto/internal/exchange/bybit"
)

// mid — середина bid/ask.
func mid(q domain.PerpQuote) float64 {
	if q.Bid <= 0 || q.Ask <= 0 {
		return 0
	}
	return (q.Bid + q.Ask) / 2.0
}

// BestDirectedCarry — лучшая из двух ориентаций (лонг bin / шорт bybit и наоборот).
func BestDirectedCarry(b, y domain.PerpQuote) (carryPct, basisPct float64, longV, shortV string) {
	mb, my := mid(b), mid(y)
	if mb <= 0 || my <= 0 {
		return -1e9, 0, "", ""
	}
	// long binance, short bybit
	c1 := (y.FundingRate - b.FundingRate) * 100
	bas1 := (my - mb) / mb * 100
	// long bybit, short binance
	c2 := (b.FundingRate - y.FundingRate) * 100
	bas2 := (mb - my) / my * 100
	if c1 >= c2 {
		return c1, bas1, "binance", "bybit"
	}
	return c2, bas2, "bybit", "binance"
}

func directedCarry(b, y domain.PerpQuote, longV, shortV string) float64 {
	if longV == "binance" && shortV == "bybit" {
		return (y.FundingRate - b.FundingRate) * 100
	}
	if longV == "bybit" && shortV == "binance" {
		return (b.FundingRate - y.FundingRate) * 100
	}
	return -1e9
}

// Runner — цикл опроса и (опционально) сделки.
type Runner struct {
	cfg Config

	http *http.Client

	bnStep, bnMin, bnMinNtl float64
	bbStep, bbMin          float64

	bnClient *binance.SignedLinearClient
	bbClient *bybitex.SignedV5Client

	open bool
	long string
	short string
}

// NewRunner — загрузка фильтров символа и клиентов.
func NewRunner(cfg Config) (*Runner, error) {
	r := &Runner{cfg: cfg, http: &http.Client{Timeout: cfg.HTTPTimeout}}

	bf, err := binance.FetchLinearSymbolFilters(r.http, cfg.BinanceFAPI, cfg.Symbol)
	if err != nil {
		return nil, fmt.Errorf("binance exchangeInfo: %w", err)
	}
	yf, err := bybitex.FetchLinearInstrumentLot(r.http, cfg.BybitURL, cfg.Symbol)
	if err != nil {
		return nil, fmt.Errorf("bybit instruments: %w", err)
	}
	r.bnStep, r.bnMin, r.bnMinNtl = bf.StepSize, bf.MinQty, bf.MinNotional
	r.bbStep, r.bbMin = yf.QtyStep, yf.MinOrderQty

	if !cfg.DryRun {
		r.bnClient = &binance.SignedLinearClient{
			Base: cfg.BinanceFAPI, Key: cfg.BinanceKey, Secret: cfg.BinanceSecret, Client: r.http,
		}
		r.bbClient = &bybitex.SignedV5Client{
			Base: cfg.BybitURL, Key: cfg.BybitKey, Secret: cfg.BybitSecret, Client: r.http,
		}
	}
	return r, nil
}

func (r *Runner) fetchQuotes(ctx context.Context) (domain.PerpQuote, domain.PerpQuote, error) {
	p := app.PerpScanParams{
		BinanceFAPI: r.cfg.BinanceFAPI, BybitURL: r.cfg.BybitURL,
		SkipKucoin: true, SkipOkx: true,
	}
	venues, _, err := app.LoadPerpVenues(r.http, p)
	if err != nil {
		return domain.PerpQuote{}, domain.PerpQuote{}, err
	}
	b := venues["binance"][r.cfg.Symbol]
	y := venues["bybit"][r.cfg.Symbol]
	if b.Symbol == "" || y.Symbol == "" {
		return domain.PerpQuote{}, domain.PerpQuote{}, fmt.Errorf("нет котировок %s на binance+bybit", r.cfg.Symbol)
	}
	_ = ctx
	return b, y, nil
}

func (r *Runner) positionFlat(symbol string) (bool, error) {
	if r.cfg.DryRun {
		// нет реальных позиций — для проверки «можно ли входить» считаем плоско
		return true, nil
	}
	bn, err := r.bnClient.LinearPositionAmt(symbol)
	if err != nil {
		return false, err
	}
	bb, err := r.bbClient.LinearSignedPositionQty(symbol)
	if err != nil {
		return false, err
	}
	eps := math.Max(1e-10, r.bnStep*1e-3)
	return math.Abs(bn) < eps && math.Abs(bb) < eps, nil
}

func (r *Runner) qtyForDirection(longV, shortV string, b, y domain.PerpQuote) (float64, string, error) {
	mb, my := mid(b), mid(y)
	var q float64
	if longV == "binance" && shortV == "bybit" {
		q = MergeQtyFromNotional(r.cfg.NotionalUSDT, mb, my, r.bnStep, r.bnMin, r.bbStep, r.bbMin)
	} else {
		q = MergeQtyFromNotional(r.cfg.NotionalUSDT, my, mb, r.bbStep, r.bbMin, r.bnStep, r.bnMin)
	}
	if q <= 0 {
		return 0, "", fmt.Errorf("объём после шагов = 0; увеличьте FCARRY_NOTIONAL_USDT")
	}
	decStep := r.bnStep
	if r.bbStep < decStep && r.bbStep > 0 {
		decStep = r.bbStep
	}
	qtyStr := FormatQty(q, decStep)
	if r.bnMinNtl > 0 {
		if longV == "binance" && q*mb < r.bnMinNtl {
			return 0, "", fmt.Errorf("номинал лонг binance %.4f < min notional %.4f", q*mb, r.bnMinNtl)
		}
		if shortV == "binance" && q*mb < r.bnMinNtl {
			return 0, "", fmt.Errorf("номинал шорт binance %.4f < min notional %.4f", q*mb, r.bnMinNtl)
		}
	}
	return q, qtyStr, nil
}

func (r *Runner) openPair(symbol, longV, shortV, qtyStr string) error {
	if r.cfg.DryRun {
		Logf("DRY-RUN: открытие long=%s short=%s qty=%s %s", longV, shortV, qtyStr, symbol)
		return nil
	}
	if err := r.marketLong(symbol, longV, qtyStr, false); err != nil {
		return fmt.Errorf("лонг %s: %w", longV, err)
	}
	if err := r.marketShort(symbol, shortV, qtyStr, false); err != nil {
		_ = r.marketLong(symbol, longV, qtyStr, true)
		return fmt.Errorf("шорт %s (лонг уже открыт): %w", shortV, err)
	}
	return nil
}

func (r *Runner) closePair(symbol, longV, shortV, qtyStr string) error {
	if r.cfg.DryRun {
		Logf("DRY-RUN: закрытие long=%s short=%s qty=%s %s", longV, shortV, qtyStr, symbol)
		return nil
	}
	// сначала закрываем шорт (покупка), затем лонг (продажа)
	if err := r.marketShort(symbol, shortV, qtyStr, true); err != nil {
		Logf("закрытие шорта %s: %v", shortV, err)
	}
	if err := r.marketLong(symbol, longV, qtyStr, true); err != nil {
		return fmt.Errorf("закрытие лонга %s: %w", longV, err)
	}
	return nil
}

func (r *Runner) marketLong(symbol, venue string, qty string, reduceOnly bool) error {
	sideBuy := true
	if reduceOnly {
		sideBuy = false
	}
	return r.execVenueSide(symbol, venue, sideBuy, qty, reduceOnly)
}

func (r *Runner) marketShort(symbol, venue string, qty string, reduceOnly bool) error {
	sideBuy := false
	if reduceOnly {
		sideBuy = true
	}
	return r.execVenueSide(symbol, venue, sideBuy, qty, reduceOnly)
}

// execVenueSide: sideBuy=true → BUY/Buy, false → SELL/Sell.
func (r *Runner) execVenueSide(symbol, venue string, sideBuy bool, qty string, reduceOnly bool) error {
	if venue == "binance" {
		side := "SELL"
		if sideBuy {
			side = "BUY"
		}
		_, err := r.bnClient.PlaceLinearMarket(symbol, side, qty, reduceOnly)
		return err
	}
	if venue == "bybit" {
		side := "Sell"
		if sideBuy {
			side = "Buy"
		}
		_, err := r.bbClient.PlaceLinearMarket(symbol, side, qty, reduceOnly)
		return err
	}
	return fmt.Errorf("неизвестная площадка %q", venue)
}

// Run — блокирующий цикл до отмены контекста.
func (r *Runner) Run(ctx context.Context) error {
	Logf("symbol=%s enter_carry%%=%.4f exit_carry%%=%.4f notional≈%.2f USDT dry_run=%v poll=%s",
		r.cfg.Symbol, r.cfg.EnterCarryPct, r.cfg.ExitCarryPct, r.cfg.NotionalUSDT, r.cfg.DryRun, r.cfg.PollInterval)
	var qtyStrMem string
	t := time.NewTicker(r.cfg.PollInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			if r.open && !r.cfg.DryRun {
				Logf("остановка: попытка закрыть позицию %s long=%s short=%s", r.cfg.Symbol, r.long, r.short)
				_ = r.closePair(r.cfg.Symbol, r.long, r.short, qtyStrMem)
			}
			return ctx.Err()
		case <-t.C:
		}
		b, y, err := r.fetchQuotes(ctx)
		if err != nil {
			Logf("котировки: %v", err)
			continue
		}
		curCarry, basis, longV, shortV := BestDirectedCarry(b, y)
		if r.open {
			if !r.cfg.DryRun {
				flatNow, ferr := r.positionFlat(r.cfg.Symbol)
				if ferr == nil && flatNow {
					Logf("позиции нулевые — сброс состояния (ручное закрытие или исполнение)")
					r.open = false
					qtyStrMem = ""
					continue
				}
			}
			live := directedCarry(b, y, r.long, r.short)
			var basLive float64
			if r.long == "binance" && r.short == "bybit" {
				mb, my := mid(b), mid(y)
				basLive = (my - mb) / mb * 100
			} else if r.long == "bybit" && r.short == "binance" {
				mb, my := mid(b), mid(y)
				basLive = (mb - my) / my * 100
			}
			Logf("OPEN carry%%=%.4f (best%%=%.4f) basis%%=%.4f long=%s short=%s",
				live, curCarry, basLive, r.long, r.short)
			if live < r.cfg.ExitCarryPct {
				Logf("выход: carry%%=%.4f < exit%%=%.4f", live, r.cfg.ExitCarryPct)
				if err := r.closePair(r.cfg.Symbol, r.long, r.short, qtyStrMem); err != nil {
					Logf("close: %v", err)
				} else {
					r.open = false
					qtyStrMem = ""
				}
			}
			continue
		}

		flat, err := r.positionFlat(r.cfg.Symbol)
		if err != nil {
			Logf("позиции: %v", err)
			continue
		}
		if !flat {
			Logf("пропуск входа: на бирже уже есть позиция по %s (flat=false)", r.cfg.Symbol)
			continue
		}

		if r.cfg.MaxBasisAbsPct > 0 && math.Abs(basis) > r.cfg.MaxBasisAbsPct {
			Logf("flat carry_best%%=%.4f basis%%=%.4f (|basis| > max %.4f) long=%s short=%s",
				curCarry, basis, r.cfg.MaxBasisAbsPct, longV, shortV)
			continue
		}

		if curCarry < r.cfg.EnterCarryPct {
			Logf("flat carry_best%%=%.4f < enter%%=%.4f basis%%=%.4f", curCarry, r.cfg.EnterCarryPct, basis)
			continue
		}

		q, qtyStr, err := r.qtyForDirection(longV, shortV, b, y)
		if err != nil {
			Logf("объём: %v", err)
			continue
		}
		_ = q
		Logf("ВХОД: carry%%=%.4f basis%%=%.4f long=%s short=%s qty=%s", curCarry, basis, longV, shortV, qtyStr)
		if err := r.openPair(r.cfg.Symbol, longV, shortV, qtyStr); err != nil {
			Logf("open: %v", err)
			continue
		}
		r.open = true
		r.long, r.short = longV, shortV
		qtyStrMem = qtyStr
	}
}

