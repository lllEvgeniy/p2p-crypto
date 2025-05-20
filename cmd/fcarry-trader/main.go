package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	"time"

	"p2p-crypto/internal/config"
	"p2p-crypto/internal/fcarry"
)

func main() {
	dotPath := os.Getenv("SCAN_DOTENV")
	if dotPath == "" {
		dotPath = ".env"
	}
	env := config.LoadDotEnvMap(dotPath)
	for k, v := range env {
		if os.Getenv(k) == "" {
			_ = os.Setenv(k, v)
		}
	}

	cfg, err := fcarry.LoadConfigFromEnv(env)
	if err != nil {
		fcarry.Logf("конфиг: %v", err)
		os.Exit(1)
	}

	r, err := fcarry.NewRunner(cfg)
	if err != nil {
		fcarry.Logf("инициализация: %v", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
		<-ch
		fcarry.Logf("сигнал остановки")
		cancel()
	}()

	if err := r.Run(ctx); err != nil && err != context.Canceled {
		fcarry.Logf("run: %v", err)
		os.Exit(1)
	}
	time.Sleep(100 * time.Millisecond)
}
