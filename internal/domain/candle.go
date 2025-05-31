package domain

// Candle — одна свеча (для графика достаточно времени закрытия и close).
type Candle struct {
	OpenTimeMs int64   `json:"open_time_ms"`
	Close      float64 `json:"close"`
}
