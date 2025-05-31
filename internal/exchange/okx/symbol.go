package okx

import (
	"strings"
)

// UnifiedFromSpotInstID — instId спота вида BASE-QUOTE → BASEQUOTE (как Binance).
func UnifiedFromSpotInstID(instID string) string {
	id := strings.ToUpper(strings.TrimSpace(instID))
	if id == "" || strings.Contains(id, "SWAP") {
		return ""
	}
	return strings.ReplaceAll(id, "-", "")
}

// UnifiedFromSwapInstID — USDT-SWAP: BTC-USDT-SWAP → BTCUSDT.
func UnifiedFromSwapInstID(instID string) string {
	id := strings.ToUpper(strings.TrimSpace(instID))
	id = strings.TrimSuffix(id, "-SWAP")
	if id == "" {
		return ""
	}
	return strings.ReplaceAll(id, "-", "")
}

// ToSpotInstID — BTCUSDT → BTC-USDT (только USDT-мажоры).
func ToSpotInstID(unified string) string {
	s := strings.ToUpper(strings.TrimSpace(unified))
	if s == "" || !strings.HasSuffix(s, "USDT") || len(s) <= 4 {
		return ""
	}
	base := strings.TrimSuffix(s, "USDT")
	if base == "" {
		return ""
	}
	return base + "-USDT"
}

// ToSwapInstID — BTCUSDT → BTC-USDT-SWAP.
func ToSwapInstID(unified string) string {
	sp := ToSpotInstID(unified)
	if sp == "" {
		return ""
	}
	return sp + "-SWAP"
}
