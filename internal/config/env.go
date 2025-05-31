package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// LoadDotEnvMap читает KEY=VALUE (не перезаписывает уже установленные переменные окружения).
func LoadDotEnvMap(path string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if i := strings.IndexByte(line, '='); i > 0 {
			k := strings.TrimSpace(line[:i])
			v := strings.TrimSpace(line[i+1:])
			v = strings.Trim(v, `"'`)
			if k != "" && os.Getenv(k) == "" {
				out[k] = v
			}
		}
	}
	return out
}

func GetenvWithMap(m map[string]string, key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	if v := strings.TrimSpace(m[key]); v != "" {
		return v
	}
	return def
}

func ParseDurationFlexible(s string, def time.Duration) time.Duration {
	s = strings.TrimSpace(s)
	if s == "" {
		return def
	}
	if d, err := time.ParseDuration(s); err == nil && d > 0 {
		return d
	}
	if sec, err := strconv.ParseFloat(strings.ReplaceAll(strings.ReplaceAll(s, ",", "."), " ", ""), 64); err == nil && sec > 0 {
		return time.Duration(sec * float64(time.Second))
	}
	return def
}
