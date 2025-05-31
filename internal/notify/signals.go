package notify

import (
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"p2p-crypto/internal/config"
	"p2p-crypto/internal/scanner"
)

// SignalsConfig — подписка на сигналы в Telegram (из .env).
type SignalsConfig struct {
	BotToken string
	ChatID   int64

	SpotEnabled bool
	FutEnabled  bool
	FundEnabled bool

	SpotEnterPct float64
	SpotExitPct  float64
	FutEnterPct  float64
	FutExitPct   float64
	FundEnterPct float64
	FundExitPct  float64
	FundMaxBasis float64 // 0 = не фильтровать; иначе |basis_mid_pct| <= порога
}

// Active — есть токен, chat id и включён хотя бы один рынок.
func (c SignalsConfig) Active() bool {
	return strings.TrimSpace(c.BotToken) != "" && c.ChatID != 0 && (c.SpotEnabled || c.FutEnabled || c.FundEnabled)
}

func parseBool01(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "1" || s == "true" || s == "yes" || s == "on"
}

func parseFloatMap(env map[string]string, key string, def float64) float64 {
	v := strings.TrimSpace(config.GetenvWithMap(env, key, ""))
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		log.Printf("notify: invalid %s=%q, use default %.4f", key, v, def)
		return def
	}
	return f
}

func parseChatID(env map[string]string) int64 {
	v := strings.TrimSpace(config.GetenvWithMap(env, "TELEGRAM_CHAT_ID", ""))
	if v == "" {
		return 0
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		log.Printf("notify: invalid TELEGRAM_CHAT_ID=%q", v)
		return 0
	}
	return n
}

// LoadSignalsConfigFromEnv читает настройки сигналов. Порог выхода для повторной подписки на «всплеск»:
// пока edge >= SpotExitPct, считаем тот же коридор; ниже SpotExitPct — можно снова слать при edge >= SpotEnterPct.
func LoadSignalsConfigFromEnv(env map[string]string) SignalsConfig {
	token := strings.TrimSpace(config.GetenvWithMap(env, "TELEGRAM_BOT_TOKEN", ""))
	chat := parseChatID(env)

	spotOn := parseBool01(config.GetenvWithMap(env, "TELEGRAM_SIGNAL_SPOT", ""))
	futOn := parseBool01(config.GetenvWithMap(env, "TELEGRAM_SIGNAL_FUTURES", ""))
	fundOn := parseBool01(config.GetenvWithMap(env, "TELEGRAM_SIGNAL_FUNDING_CARRY", ""))

	commonMin := parseFloatMap(env, "TELEGRAM_SIGNAL_MIN_EDGE_PCT", 0)
	spotEnter := parseFloatMap(env, "TELEGRAM_SIGNAL_SPOT_MIN_EDGE_PCT", -1)
	if spotEnter < 0 {
		spotEnter = commonMin
	}
	futEnter := parseFloatMap(env, "TELEGRAM_SIGNAL_FUT_MIN_EDGE_PCT", -1)
	if futEnter < 0 {
		futEnter = parseFloatMap(env, "TELEGRAM_SIGNAL_FUTURES_MIN_EDGE_PCT", -1)
	}
	if futEnter < 0 {
		futEnter = commonMin
	}

	spotExit := parseFloatMap(env, "TELEGRAM_SIGNAL_SPOT_EXIT_EDGE_PCT", -1)
	if spotExit < 0 {
		spotExit = spotEnter
	}
	if spotExit > spotEnter {
		spotExit = spotEnter
	}

	futExit := parseFloatMap(env, "TELEGRAM_SIGNAL_FUT_EXIT_EDGE_PCT", -1)
	if futExit < 0 {
		futExit = futEnter
	}
	if futExit > futEnter {
		futExit = futEnter
	}

	fundEnter := parseFloatMap(env, "TELEGRAM_SIGNAL_FUNDING_CARRY_MIN_CARRY_PCT", -1)
	if fundEnter < 0 {
		fundEnter = parseFloatMap(env, "TELEGRAM_SIGNAL_FUNDING_MIN_CARRY_PCT", 0.03)
	}
	fundExit := parseFloatMap(env, "TELEGRAM_SIGNAL_FUNDING_CARRY_EXIT_CARRY_PCT", -1)
	if fundExit < 0 {
		fundExit = fundEnter * 0.75
	}
	if fundExit > fundEnter {
		fundExit = fundEnter
	}
	fundMaxBasis := parseFloatMap(env, "TELEGRAM_SIGNAL_FUNDING_CARRY_MAX_BASIS_ABS_PCT", 0)

	return SignalsConfig{
		BotToken:     token,
		ChatID:       chat,
		SpotEnabled:  spotOn,
		FutEnabled:   futOn,
		FundEnabled:  fundOn,
		SpotEnterPct: spotEnter,
		SpotExitPct:  spotExit,
		FutEnterPct:  futEnter,
		FutExitPct:   futExit,
		FundEnterPct: fundEnter,
		FundExitPct:  fundExit,
		FundMaxBasis: fundMaxBasis,
	}
}

// --- гистерезис: не спамим, пока edge не опустится ниже exit ---

type edgeArm struct {
	mu       sync.Mutex
	enterPct float64
	exitPct  float64
	armed    map[string]bool // true = уже отправили за текущий «подъём», сброс при edge < exit или пропажа ключа
}

func newEdgeArm(enter, exit float64) *edgeArm {
	if exit > enter {
		exit = enter
	}
	return &edgeArm{
		enterPct: enter,
		exitPct:  exit,
		armed:    make(map[string]bool),
	}
}

// tick возвращает ключи, по которым нужно отправить сигнал (новый вход в коридор).
func (a *edgeArm) tick(current map[string]float64, now time.Time) []string {
	a.mu.Lock()
	defer a.mu.Unlock()

	for k := range a.armed {
		if _, ok := current[k]; !ok {
			delete(a.armed, k)
		}
	}
	var fire []string
	for k, edge := range current {
		if edge >= a.enterPct {
			if !a.armed[k] {
				a.armed[k] = true
				fire = append(fire, k)
			}
		} else if edge < a.exitPct {
			delete(a.armed, k)
		}
	}
	_ = now
	return fire
}

// TelegramSignals — отправка сигналов в чат.
type TelegramSignals struct {
	cfg       SignalsConfig
	bot       *tgbotapi.BotAPI
	spotArm   *edgeArm
	futArm    *edgeArm
	fundArm   *edgeArm
	spotByKey map[string]scanner.CrossOpportunity
	futByKey  map[string]scanner.PerpCrossOpportunity
	fundByKey map[string]scanner.FundingCarryOpportunity
	mu        sync.Mutex
}

// NewTelegramSignals создаёт клиент; cfg должна быть Active().
func NewTelegramSignals(cfg SignalsConfig) (*TelegramSignals, error) {
	bot, err := tgbotapi.NewBotAPI(cfg.BotToken)
	if err != nil {
		return nil, err
	}
	return &TelegramSignals{
		cfg:       cfg,
		bot:       bot,
		spotArm:   newEdgeArm(cfg.SpotEnterPct, cfg.SpotExitPct),
		futArm:    newEdgeArm(cfg.FutEnterPct, cfg.FutExitPct),
		fundArm:   newEdgeArm(cfg.FundEnterPct, cfg.FundExitPct),
		spotByKey: make(map[string]scanner.CrossOpportunity),
		futByKey:  make(map[string]scanner.PerpCrossOpportunity),
		fundByKey: make(map[string]scanner.FundingCarryOpportunity),
	}, nil
}

func spotKey(o scanner.CrossOpportunity) string {
	return o.Symbol + "|" + o.BuyVenue + "|" + o.SellVenue
}

func futKey(o scanner.PerpCrossOpportunity) string {
	return o.Symbol + "|" + o.BuyVenue + "|" + o.SellVenue
}

func fundKey(o scanner.FundingCarryOpportunity) string {
	if o.Key != "" {
		return o.Key
	}
	return o.Symbol + "|" + o.LongVenue + "|" + o.ShortVenue
}

// ProcessSpot вызывать после каждого успешного спот-скана.
func (s *TelegramSignals) ProcessSpot(ops []scanner.CrossOpportunity, now time.Time) {
	if !s.cfg.SpotEnabled {
		return
	}
	s.mu.Lock()
	cur := make(map[string]float64, len(ops))
	for _, o := range ops {
		k := spotKey(o)
		cur[k] = o.BestEdgePct
		s.spotByKey[k] = o
	}
	keys := s.spotArm.tick(cur, now)
	for k := range s.spotByKey {
		if _, ok := cur[k]; !ok {
			delete(s.spotByKey, k)
		}
	}
	s.mu.Unlock()

	for _, k := range keys {
		s.mu.Lock()
		o, ok := s.spotByKey[k]
		s.mu.Unlock()
		if !ok {
			continue
		}
		s.send(formatSpot(o))
	}
}

// ProcessFutures — после успешного скана перпов.
func (s *TelegramSignals) ProcessFutures(ops []scanner.PerpCrossOpportunity, now time.Time) {
	if !s.cfg.FutEnabled {
		return
	}
	s.mu.Lock()
	cur := make(map[string]float64, len(ops))
	for _, o := range ops {
		k := futKey(o)
		cur[k] = o.BestEdgePct
		s.futByKey[k] = o
	}
	keys := s.futArm.tick(cur, now)
	for k := range s.futByKey {
		if _, ok := cur[k]; !ok {
			delete(s.futByKey, k)
		}
	}
	s.mu.Unlock()

	for _, k := range keys {
		s.mu.Lock()
		o, ok := s.futByKey[k]
		s.mu.Unlock()
		if !ok {
			continue
		}
		s.send(formatFut(o))
	}
}

// ProcessFundingCarry — после успешного funding-carry скана.
func (s *TelegramSignals) ProcessFundingCarry(ops []scanner.FundingCarryOpportunity, now time.Time) {
	if !s.cfg.FundEnabled {
		return
	}
	s.mu.Lock()
	cur := make(map[string]float64, len(ops))
	for _, o := range ops {
		if s.cfg.FundMaxBasis > 0 && math.Abs(o.BasisMidPct) > s.cfg.FundMaxBasis {
			continue
		}
		k := fundKey(o)
		cur[k] = o.CarryFundingPct
		s.fundByKey[k] = o
	}
	keys := s.fundArm.tick(cur, now)
	for k := range s.fundByKey {
		if _, ok := cur[k]; !ok {
			delete(s.fundByKey, k)
		}
	}
	s.mu.Unlock()

	for _, k := range keys {
		s.mu.Lock()
		o, ok := s.fundByKey[k]
		s.mu.Unlock()
		if !ok {
			continue
		}
		s.send(formatFundingCarry(o))
	}
}

func (s *TelegramSignals) send(text string) {
	if len(text) > 4000 {
		text = text[:3990] + "\n…"
	}
	m := tgbotapi.NewMessage(s.cfg.ChatID, text)
	m.DisableWebPagePreview = true
	if _, err := s.bot.Send(m); err != nil {
		log.Printf("notify: telegram send: %v", err)
	}
}

func formatSpot(o scanner.CrossOpportunity) string {
	return fmt.Sprintf("📈 SPOT %s  edge %.3f%%\n%s → %s  (ask %.8g / bid %.8g)\n%s",
		o.Symbol, o.BestEdgePct, o.BuyVenue, o.SellVenue, o.BuyAsk, o.SellBid, o.BestDirection)
}

func formatFut(o scanner.PerpCrossOpportunity) string {
	return fmt.Sprintf("📊 PERP %s  edge %.3f%%\n%s → %s  (ask %.8g / bid %.8g)\nfunding buy %.5f%% sell %.5f%%\n%s",
		o.Symbol, o.BestEdgePct, o.BuyVenue, o.SellVenue, o.BuyAsk, o.SellBid,
		100*o.BuyFundingRate, 100*o.SellFundingRate, o.BestDirection)
}

func formatFundingCarry(o scanner.FundingCarryOpportunity) string {
	mins := "—"
	if o.MinutesToNextFunding >= 0 {
		mins = fmt.Sprintf("%d мин", o.MinutesToNextFunding)
	}
	return fmt.Sprintf(
		"💰 FUNDING %s  carry %.4f%%  APR≈%.1f%%\nlong %s  short %s\nbasis %.3f%%  $/10k≈%.2f  до funding %s\nf long %.5f%%  f short %.5f%%",
		o.Symbol, o.CarryFundingPct, o.CarryAPREstPct,
		o.LongVenue, o.ShortVenue, o.BasisMidPct, o.CarryUSDPer10k, mins,
		100*o.LongFundingRate, 100*o.ShortFundingRate,
	)
}

// LogStartup пишет в лог активные пороги (без токена).
func LogStartup(cfg SignalsConfig) {
	if !cfg.Active() {
		return
	}
	log.Printf("notify: telegram signals on → chat_id=%d spot=%v (enter≥%.4f exit<%.4f) fut=%v (enter≥%.4f exit<%.4f) fund=%v (enter≥%.4f exit<%.4f max|basis|≤%.4f)",
		cfg.ChatID, cfg.SpotEnabled, cfg.SpotEnterPct, cfg.SpotExitPct,
		cfg.FutEnabled, cfg.FutEnterPct, cfg.FutExitPct,
		cfg.FundEnabled, cfg.FundEnterPct, cfg.FundExitPct, cfg.FundMaxBasis)
}
