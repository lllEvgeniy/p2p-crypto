package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"math"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"p2p-crypto/internal/app"
	"p2p-crypto/internal/config"
	"p2p-crypto/internal/corridorlog"
	"p2p-crypto/internal/notify"
	"p2p-crypto/internal/ui"
)

//go:embed web/*
var webAssets embed.FS

type server struct {
	http    *http.Client
	params  app.ScanParams
	tracker *ui.Tracker
	// перпы (отдельная страница /futures.html)
	perpParams  app.PerpScanParams
	perpTracker *ui.PerpTracker
	// funding carry (/funding.html)
	fundingCarryFilter  app.FundingCarryFilterParams
	fundingCarryTracker *ui.FundingCarryTracker
	fundingCorrEnter    float64
	fundingCorrExit     float64
	fundingLogFile      string
	fundingLogMinCarry  float64
	fundingHistory      *ui.FundingHistory
	pollMs              int
	minEdge             float64
	maxEdge             float64
	// пороги коридора по edge (для JSON и отладки)
	corrEnter float64
	corrExit  float64
	// файл: коридор + edge > SCAN_CORRIDOR_DEBUG_MIN_EDGE_PCT — пишет фоновый runCorridorFileLogPoll (см. corridorlog)
	corrDebugFile    string
	corrDebugMinEdge float64
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	minEdge := flag.Float64("min-edge", 0, "min edge % (см. SCAN_MIN_EDGE_PCT в .env)")
	maxEdge := flag.Float64("max-edge", 10, "max edge %")
	symbols := flag.String("symbols", "", "CSV символов")
	noKucoin := flag.Bool("no-kucoin", false, "без KuCoin")
	noOkx := flag.Bool("no-okx", false, "без OKX")
	flag.Parse()

	dotPath := os.Getenv("SCAN_DOTENV")
	if dotPath == "" {
		dotPath = ".env"
	}
	env := config.LoadDotEnvMap(dotPath)
	for k, v := range env {
		if strings.TrimSpace(os.Getenv(k)) == "" {
			_ = os.Setenv(k, v)
		}
	}

	timeout := config.ParseDurationFlexible(config.GetenvWithMap(env, "HTTP_TIMEOUT", ""), 45*time.Second)
	minP, maxP := app.EffectiveMinMax(env, *minEdge, *maxEdge)
	pollSec := 30
	if v := strings.TrimSpace(config.GetenvWithMap(env, "SCAN_UI_POLL_SEC", "")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			pollSec = n
		}
	}
	listen := strings.TrimSpace(config.GetenvWithMap(env, "SCAN_UI_ADDR", ""))
	if listen == "" {
		listen = *addr
	}

	sp := app.LoadScanParamsFromEnv(env)
	sp.SkipKucoin = sp.SkipKucoin || *noKucoin
	sp.SkipOkx = sp.SkipOkx || *noOkx
	sp.MinEdgePct = minP
	sp.MaxEdgePct = maxP
	sp.SymbolFilter = app.SymbolFilterFromEnvOrFlag(env, *symbols)

	perpP := app.LoadPerpScanParamsFromEnv(env)
	perpP.SkipKucoin = perpP.SkipKucoin || *noKucoin
	perpP.SkipOkx = perpP.SkipOkx || *noOkx
	perpP.MinEdgePct = minP
	perpP.MaxEdgePct = maxP
	perpP.SymbolFilter = app.SymbolFilterFromEnvOrFlag(env, *symbols)

	corrEnter := math.Inf(-1)
	if v := strings.TrimSpace(config.GetenvWithMap(env, "SCAN_CORRIDOR_MIN_EDGE_PCT", "")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			corrEnter = f
		}
	}
	corrExit := corrEnter
	if v := strings.TrimSpace(config.GetenvWithMap(env, "SCAN_CORRIDOR_EXIT_EDGE_PCT", "")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			corrExit = f
		}
	}

	corrDbgFile := strings.TrimSpace(config.GetenvWithMap(env, "SCAN_CORRIDOR_DEBUG_FILE", ""))
	corrDbgMin := corridorlog.MinEdgeFromEnv(env)

	fundingCorrEnter := math.Inf(-1)
	if v := strings.TrimSpace(config.GetenvWithMap(env, "SCAN_FUNDING_CORRIDOR_MIN_CARRY_PCT", "")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			fundingCorrEnter = f
		}
	}
	fundingCorrExit := fundingCorrEnter
	if v := strings.TrimSpace(config.GetenvWithMap(env, "SCAN_FUNDING_CORRIDOR_EXIT_CARRY_PCT", "")); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil {
			fundingCorrExit = f
		}
	}
	fundingLogFile := strings.TrimSpace(config.GetenvWithMap(env, "SCAN_FUNDING_CARRY_LOG_FILE", ""))
	fundingLogMin := corridorlog.MinFundingCarryLogFromEnv(env)
	fundingFilter := app.LoadFundingCarryFilterFromEnv(env)

	srv := &server{
		http:                &http.Client{Timeout: timeout},
		params:              sp,
		tracker:             ui.NewTracker(corrEnter, corrExit),
		perpParams:          perpP,
		perpTracker:         ui.NewPerpTracker(corrEnter, corrExit),
		fundingCarryFilter:  fundingFilter,
		fundingCarryTracker: ui.NewFundingCarryTracker(fundingCorrEnter, fundingCorrExit),
		fundingCorrEnter:    fundingCorrEnter,
		fundingCorrExit:     fundingCorrExit,
		fundingLogFile:      fundingLogFile,
		fundingLogMinCarry:  fundingLogMin,
		fundingHistory:      ui.NewFundingHistory(240),
		pollMs:              pollSec * 1000,
		minEdge:             minP,
		maxEdge:             maxP,
		corrEnter:           corrEnter,
		corrExit:            corrExit,
		corrDebugFile:       corrDbgFile,
		corrDebugMinEdge:    corrDbgMin,
	}
	if corrDbgFile != "" {
		log.Printf("corridor debug log → %s (edge > %.2f%% и активный коридор)", corrDbgFile, corrDbgMin)
	}
	if fundingLogFile != "" {
		log.Printf("funding carry log → %s (carry %% > %.4f и активный коридор по carry)", fundingLogFile, fundingLogMin)
	}

	sub, err := fs.Sub(webAssets, "web")
	if err != nil {
		log.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/scan", srv.handleScan)
	mux.HandleFunc("/api/futures-scan", srv.handleFuturesScan)
	mux.HandleFunc("/api/funding-carry-scan", srv.handleFundingCarryScan)
	mux.HandleFunc("/api/funding-carry-history", srv.handleFundingCarryHistory)
	mux.HandleFunc("/api/futures-klines", srv.handleFuturesKlines)
	mux.HandleFunc("/api/klines", srv.handleKlines)
	mux.Handle("/", http.FileServer(http.FS(sub)))

	go runFundingBackgroundPoll(srv)
	log.Printf("funding carry: фоновый опрос каждые %ds (история carry/basis в памяти)", pollSec)
	if corridorFileLogPollWanted(srv) {
		go runCorridorFileLogPoll(srv)
		log.Printf("файловый лог коридора: фоновый опрос каждые %ds (не зависит от UI)", pollSec)
	}

	sigCfg := notify.LoadSignalsConfigFromEnv(env)
	if sigCfg.Active() {
		go func() {
			tg, err := notify.NewTelegramSignals(sigCfg)
			if err != nil {
				log.Printf("notify: не удалось включить сигналы: %v", err)
				return
			}
			notify.LogStartup(sigCfg)
			if sigCfg.SpotEnterPct <= 0 && sigCfg.FutEnterPct <= 0 && sigCfg.FundEnterPct <= 0 {
				log.Printf("notify: пороги enter=0 — возможен шквал сообщений; задайте TELEGRAM_SIGNAL_*_MIN_EDGE_PCT")
			}
			runTelegramSignalPoll(srv, tg, sigCfg)
		}()
	}

	log.Printf("spread-ui http://%s  (poll %ds)\n", listen, pollSec)
	if err := http.ListenAndServe(listen, mux); err != nil {
		log.Fatal(err)
	}
}

func runTelegramSignalPoll(srv *server, tg *notify.TelegramSignals, cfg notify.SignalsConfig) {
	interval := time.Duration(srv.pollMs) * time.Millisecond
	if interval < 5*time.Second {
		interval = 5 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	runOnce := func() {
		now := time.Now()
		if cfg.SpotEnabled {
			_, ops, _, err := app.RunScan(srv.http, srv.params)
			if err != nil {
				log.Printf("notify: spot scan: %v", err)
			} else {
				tg.ProcessSpot(ops, now)
			}
		}
		if cfg.FutEnabled {
			_, ops, _, err := app.RunPerpScan(srv.http, srv.perpParams)
			if err != nil {
				log.Printf("notify: futures scan: %v", err)
			} else {
				tg.ProcessFutures(ops, now)
			}
		}
		if cfg.FundEnabled {
			ops, _, err := app.RunFundingCarryScan(srv.http, srv.perpParams, srv.fundingCarryFilter)
			if err != nil {
				log.Printf("notify: funding carry scan: %v", err)
			} else {
				tg.ProcessFundingCarry(ops, now)
			}
		}
	}
	runOnce()
	for range ticker.C {
		runOnce()
	}
}

// runCorridorFileLogPoll — запись в SCAN_CORRIDOR_DEBUG_FILE / SCAN_FUNDING_CARRY_LOG_FILE независимо от открытого UI
// (раньше лог вызывался только из HTTP-обработчиков при опросе браузером).
func runCorridorFileLogPoll(s *server) {
	interval := time.Duration(s.pollMs) * time.Millisecond
	if interval < 5*time.Second {
		interval = 5 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	runOnce := func() {
		now := time.Now()
		if strings.TrimSpace(s.corrDebugFile) != "" {
			if _, ops, _, err := app.RunScan(s.http, s.params); err != nil {
				log.Printf("corridorlog poll: spot: %v", err)
			} else {
				tracked := s.tracker.Apply(ops, now)
				corridorlog.AppendSpotIf(s.corrDebugFile, s.corrDebugMinEdge, tracked, now)
			}
			if _, ops, _, err := app.RunPerpScan(s.http, s.perpParams); err != nil {
				log.Printf("corridorlog poll: futures: %v", err)
			} else {
				tracked := s.perpTracker.Apply(ops, now)
				corridorlog.AppendFutIf(s.corrDebugFile, s.corrDebugMinEdge, tracked, now)
			}
		}
	}
	runOnce()
	for range ticker.C {
		runOnce()
	}
}

// runFundingBackgroundPoll — carry-скан, трекер коридора, история в RAM и опционально файл.
func runFundingBackgroundPoll(s *server) {
	interval := time.Duration(s.pollMs) * time.Millisecond
	if interval < 5*time.Second {
		interval = 5 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	runOnce := func() {
		now := time.Now()
		ops, _, err := app.RunFundingCarryScan(s.http, s.perpParams, s.fundingCarryFilter)
		if err != nil {
			log.Printf("funding poll: %v", err)
			return
		}
		tracked := s.fundingCarryTracker.Apply(ops, now)
		s.recordFundingHistory(tracked, now)
		corridorlog.AppendFundingCarryIf(s.fundingLogFile, s.fundingLogMinCarry, tracked, now)
	}
	runOnce()
	for range ticker.C {
		runOnce()
	}
}

func (s *server) recordFundingHistory(rows []ui.TrackedFundingCarryRow, now time.Time) {
	if s.fundingHistory != nil {
		s.fundingHistory.Record(rows, now)
	}
}

func (s *server) handleFundingCarryHistory(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	symbol := strings.TrimSpace(q.Get("symbol"))
	longV := strings.TrimSpace(q.Get("long_venue"))
	shortV := strings.TrimSpace(q.Get("short_venue"))
	if symbol == "" || longV == "" || shortV == "" {
		http.Error(w, "need symbol, long_venue, short_venue", http.StatusBadRequest)
		return
	}
	pts := []ui.FundingHistoryPoint{}
	if s.fundingHistory != nil {
		pts = s.fundingHistory.Series(symbol, longV, shortV)
	}
	if pts == nil {
		pts = []ui.FundingHistoryPoint{}
	}
	labels := make([]string, len(pts))
	carry := make([]float64, len(pts))
	basis := make([]float64, len(pts))
	net := make([]float64, len(pts))
	for i, p := range pts {
		labels[i] = time.UnixMilli(p.TsMs).UTC().Format(time.RFC3339)
		carry[i] = p.CarryPct
		basis[i] = p.BasisPct
		net[i] = p.CarryMinusBasis
	}
	out := struct {
		Symbol    string    `json:"symbol"`
		LongVenue string    `json:"long_venue"`
		ShortVenue string   `json:"short_venue"`
		LabelsISO []string  `json:"labels_iso"`
		CarryPct  []float64 `json:"carry_pct"`
		BasisPct  []float64 `json:"basis_pct"`
		NetPct    []float64 `json:"net_pct"`
		Points    int       `json:"points_used"`
	}{
		Symbol: symbol, LongVenue: longV, ShortVenue: shortV,
		LabelsISO: labels, CarryPct: carry, BasisPct: basis, NetPct: net,
		Points: len(pts),
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(out)
}

func corridorFileLogPollWanted(s *server) bool {
	return strings.TrimSpace(s.corrDebugFile) != ""
}

func (s *server) handleScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	_, ops, st, err := app.RunScan(s.http, s.params)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	now := time.Now()
	tracked := s.tracker.Apply(ops, now)

	type scanResp struct {
		GeneratedAt      string          `json:"generated_at"`
		PollMs           int             `json:"poll_ms"`
		BinancePairs     int             `json:"binance_pairs"`
		BybitPairs       int             `json:"bybit_pairs"`
		KucoinPairs      int             `json:"kucoin_pairs"`
		KucoinError      string          `json:"kucoin_error,omitempty"`
		OkxPairs         int             `json:"okx_pairs"`
		OkxError         string          `json:"okx_error,omitempty"`
		DexPairs         int             `json:"dex_pairs,omitempty"`
		DexError         string          `json:"dex_error,omitempty"`
		Symbols2Plus     int             `json:"symbols_on_2plus_venues"`
		MinEdgePct       float64         `json:"min_edge_pct"`
		MaxEdgePct       float64         `json:"max_edge_pct"`
		CorridorEnterPct *float64        `json:"corridor_enter_pct,omitempty"`
		CorridorExitPct  *float64        `json:"corridor_exit_pct,omitempty"`
		Opportunities    []ui.TrackedRow `json:"opportunities"`
		Note             string          `json:"note"`
	}
	resp := scanResp{
		GeneratedAt:   now.UTC().Format(time.RFC3339),
		PollMs:        s.pollMs,
		BinancePairs:  st.BinancePairs,
		BybitPairs:    st.BybitPairs,
		KucoinPairs:   st.KucoinPairs,
		KucoinError:   st.KucoinErr,
		OkxPairs:      st.OkxPairs,
		OkxError:      st.OkxErr,
		DexPairs:      st.DexPairs,
		DexError:      st.DexErr,
		Symbols2Plus:  st.Symbols2Plus,
		MinEdgePct:    s.minEdge,
		MaxEdgePct:    s.maxEdge,
		Opportunities: tracked,
		Note:          "corridor_seconds — время в коридоре по порогу edge (см. corridor_enter_pct / corridor_exit_pct в JSON и README); график — close, не bid/ask. Площадка dex (опционально, SCAN_DEX_LLAMA): индикативные цены DefiLlama coingecko + синтетический bid/ask, не ордербук DEX.",
	}
	if !math.IsInf(s.corrEnter, -1) {
		e, x := s.corrEnter, s.corrExit
		resp.CorridorEnterPct = &e
		resp.CorridorExitPct = &x
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *server) handleFuturesScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	_, ops, st, err := app.RunPerpScan(s.http, s.perpParams)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	now := time.Now()
	tracked := s.perpTracker.Apply(ops, now)

	type futResp struct {
		GeneratedAt          string              `json:"generated_at"`
		PollMs               int                 `json:"poll_ms"`
		BinancePerps         int                 `json:"binance_perps"`
		BybitPerps           int                 `json:"bybit_perps"`
		KucoinPerps          int                 `json:"kucoin_perps"`
		KucoinError          string              `json:"kucoin_error,omitempty"`
		OkxPerps             int                 `json:"okx_perps"`
		OkxError             string              `json:"okx_error,omitempty"`
		SymbolsOn2PlusVenues int                 `json:"symbols_on_2plus_venues"`
		MinEdgePct           float64             `json:"min_edge_pct"`
		MaxEdgePct           float64             `json:"max_edge_pct"`
		CorridorEnterPct     *float64            `json:"corridor_enter_pct,omitempty"`
		CorridorExitPct      *float64            `json:"corridor_exit_pct,omitempty"`
		Opportunities        []ui.TrackedPerpRow `json:"opportunities"`
		Note                 string              `json:"note"`
	}
	resp := futResp{
		GeneratedAt:          now.UTC().Format(time.RFC3339),
		PollMs:               s.pollMs,
		BinancePerps:         st.BinancePerps,
		BybitPerps:           st.BybitPerps,
		KucoinPerps:          st.KucoinPerps,
		KucoinError:          st.KucoinErr,
		OkxPerps:             st.OkxPerps,
		OkxError:             st.OkxErr,
		SymbolsOn2PlusVenues: st.Symbols2Plus,
		MinEdgePct:           s.minEdge,
		MaxEdgePct:           s.maxEdge,
		Opportunities:        tracked,
		Note:                 "USDT-M перпы: edge по bid/ask; funding из API; график — perp close через /api/futures-klines. Без комиссий.",
	}
	if !math.IsInf(s.corrEnter, -1) {
		e, x := s.corrEnter, s.corrExit
		resp.CorridorEnterPct = &e
		resp.CorridorExitPct = &x
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *server) handleFundingCarryScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	ops, st, err := app.RunFundingCarryScan(s.http, s.perpParams, s.fundingCarryFilter)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	now := time.Now()
	tracked := s.fundingCarryTracker.Apply(ops, now)
	s.recordFundingHistory(tracked, now)
	corridorlog.AppendFundingCarryIf(s.fundingLogFile, s.fundingLogMinCarry, tracked, now)

	type fundResp struct {
		GeneratedAt           string                      `json:"generated_at"`
		PollMs                int                         `json:"poll_ms"`
		BinancePerps          int                         `json:"binance_perps"`
		BybitPerps            int                         `json:"bybit_perps"`
		KucoinPerps           int                         `json:"kucoin_perps"`
		KucoinError           string                      `json:"kucoin_error,omitempty"`
		OkxPerps              int                         `json:"okx_perps"`
		OkxError              string                      `json:"okx_error,omitempty"`
		SymbolsOn2PlusVenues  int                         `json:"symbols_on_2plus_venues"`
		MinCarryPct           float64                     `json:"min_carry_pct"`
		MaxBasisAbsPct        float64                     `json:"max_basis_abs_pct"`
		CorridorEnterCarryPct *float64                    `json:"corridor_enter_carry_pct,omitempty"`
		CorridorExitCarryPct  *float64                    `json:"corridor_exit_carry_pct,omitempty"`
		Opportunities         []ui.TrackedFundingCarryRow `json:"opportunities"`
		Note                  string                      `json:"note"`
	}
	resp := fundResp{
		GeneratedAt:          now.UTC().Format(time.RFC3339),
		PollMs:               s.pollMs,
		BinancePerps:         st.BinancePerps,
		BybitPerps:           st.BybitPerps,
		KucoinPerps:          st.KucoinPerps,
		KucoinError:          st.KucoinErr,
		OkxPerps:             st.OkxPerps,
		OkxError:             st.OkxErr,
		SymbolsOn2PlusVenues: st.Symbols2Plus,
		MinCarryPct:          s.fundingCarryFilter.MinCarryPct,
		MaxBasisAbsPct:       s.fundingCarryFilter.MaxBasisAbsPct,
		Opportunities:        tracked,
		Note:                 "carry_funding_pct ≈ (funding_short − funding_long)×100 за период выплаты; знак как у API бирж (long платит при положительном rate). basis_mid_pct — расхождение mid по двум перпам; не PnL и не комиссии.",
	}
	if !math.IsInf(s.fundingCorrEnter, -1) {
		e, x := s.fundingCorrEnter, s.fundingCorrExit
		resp.CorridorEnterCarryPct = &e
		resp.CorridorExitCarryPct = &x
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *server) handleFuturesKlines(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	symbol := strings.TrimSpace(q.Get("symbol"))
	buyV := strings.TrimSpace(q.Get("buy_venue"))
	sellV := strings.TrimSpace(q.Get("sell_venue"))
	interval := strings.TrimSpace(q.Get("interval"))
	if interval == "" {
		interval = "1h"
	}
	if symbol == "" || buyV == "" || sellV == "" {
		http.Error(w, "need symbol, buy_venue, sell_venue", http.StatusBadRequest)
		return
	}

	a, err := app.FetchPerpKlinesForVenue(s.http, s.perpParams, buyV, symbol, interval)
	if err != nil {
		http.Error(w, fmt.Sprintf("buy perp klines: %v", err), http.StatusBadGateway)
		return
	}
	b, err := app.FetchPerpKlinesForVenue(s.http, s.perpParams, sellV, symbol, interval)
	if err != nil {
		http.Error(w, fmt.Sprintf("sell perp klines: %v", err), http.StatusBadGateway)
		return
	}
	times, ca, cb := ui.AlignCloseByTime(a, b)
	labels := make([]string, len(times))
	for i, ms := range times {
		labels[i] = time.UnixMilli(ms).UTC().Format(time.RFC3339)
	}

	out := struct {
		Symbol     string    `json:"symbol"`
		BuyVenue   string    `json:"buy_venue"`
		SellVenue  string    `json:"sell_venue"`
		Interval   string    `json:"interval"`
		LabelsISO  []string  `json:"labels_iso"`
		BuyClose   []float64 `json:"buy_close"`
		SellClose  []float64 `json:"sell_close"`
		PointsUsed int       `json:"points_used"`
	}{
		Symbol:     symbol,
		BuyVenue:   buyV,
		SellVenue:  sellV,
		Interval:   interval,
		LabelsISO:  labels,
		BuyClose:   ca,
		SellClose:  cb,
		PointsUsed: len(times),
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(out)
}

func (s *server) handleKlines(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	symbol := strings.TrimSpace(q.Get("symbol"))
	buyV := strings.TrimSpace(q.Get("buy_venue"))
	sellV := strings.TrimSpace(q.Get("sell_venue"))
	interval := strings.TrimSpace(q.Get("interval"))
	if interval == "" {
		interval = "1h"
	}
	if symbol == "" || buyV == "" || sellV == "" {
		http.Error(w, "need symbol, buy_venue, sell_venue", http.StatusBadRequest)
		return
	}

	a, err := app.FetchKlinesForVenue(s.http, s.params, buyV, symbol, interval)
	if err != nil {
		http.Error(w, fmt.Sprintf("buy klines: %v", err), http.StatusBadGateway)
		return
	}
	b, err := app.FetchKlinesForVenue(s.http, s.params, sellV, symbol, interval)
	if err != nil {
		http.Error(w, fmt.Sprintf("sell klines: %v", err), http.StatusBadGateway)
		return
	}
	times, ca, cb := ui.AlignCloseByTime(a, b)
	labels := make([]string, len(times))
	for i, ms := range times {
		labels[i] = time.UnixMilli(ms).UTC().Format(time.RFC3339)
	}

	out := struct {
		Symbol     string    `json:"symbol"`
		BuyVenue   string    `json:"buy_venue"`
		SellVenue  string    `json:"sell_venue"`
		Interval   string    `json:"interval"`
		LabelsISO  []string  `json:"labels_iso"`
		BuyClose   []float64 `json:"buy_close"`
		SellClose  []float64 `json:"sell_close"`
		PointsUsed int       `json:"points_used"`
	}{
		Symbol:     symbol,
		BuyVenue:   buyV,
		SellVenue:  sellV,
		Interval:   interval,
		LabelsISO:  labels,
		BuyClose:   ca,
		SellClose:  cb,
		PointsUsed: len(times),
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(out)
}
