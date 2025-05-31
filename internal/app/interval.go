package app

import "fmt"

// ResolveKlineParams переводит UI-interval (5m, 15m, 1h, 4h, 1d) в параметры API бирж.
func ResolveKlineParams(ui string) (binanceInterval, bybitInterval, kucoinType, okxBar string, err error) {
	switch ui {
	case "15m":
		return "15m", "15", "15min", "15m", nil
	case "1h":
		return "1h", "60", "1hour", "1H", nil
	case "4h":
		return "4h", "240", "4hour", "4H", nil
	case "1d":
		return "1d", "D", "1day", "1D", nil
	case "5m":
		return "5m", "5", "5min", "5m", nil
	default:
		return "", "", "", "", fmt.Errorf("неизвестный interval=%q (допустимо: 5m,15m,1h,4h,1d)", ui)
	}
}

// ResolveLlamaChartPeriod — тот же UI-interval для DefiLlama /chart ?period=…
func ResolveLlamaChartPeriod(ui string) (string, error) {
	switch ui {
	case "5m", "15m", "1h", "4h", "1d":
		return ui, nil
	default:
		return "", fmt.Errorf("неизвестный interval=%q (допустимо: 5m,15m,1h,4h,1d)", ui)
	}
}
