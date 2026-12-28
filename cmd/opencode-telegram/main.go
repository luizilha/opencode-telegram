package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"opencode-telegram/internal/bridge"
	"opencode-telegram/internal/opencode"
	"opencode-telegram/internal/telegram"
)

func main() {
	os.Exit(run())
}

func run() int {
	cfg, err := bridge.LoadConfig("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "[bridge] %v\n", err)
		return 1
	}
	logger := bridge.NewLogger(cfg.LogPath)
	store := bridge.NewStore(cfg.StatePath)
	if err := store.Load(); err != nil {
		logger.Printf("state load failed: %v", err)
	}

	// Keep local log/state private (they can contain sensitive information).
	for _, path := range []string{cfg.LogPath, cfg.StatePath} {
		if _, err := os.Stat(path); err == nil {
			_ = os.Chmod(path, 0o600)
		}
	}

	tg := telegram.NewClient(telegram.Options{
		Token:    cfg.Token,
		MaxChars: cfg.MaxChars,
		Logf:     logger.Printf,
	})
	oc := opencode.NewClient(cfg.OpenCodeBin, cfg.Cwd)
	oc.Logf = logger.Printf
	app := bridge.NewApp(cfg, store, tg, oc, logger.Printf)

	if os.Getenv("OPENCODE_TELEGRAM_NO_POLL") != "" {
		return 0
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(sigCh)
	sigReceived := make(chan os.Signal, 1)
	go func() {
		sig := <-sigCh
		sigReceived <- sig
		cancel()
	}()

	runErr := app.Run(ctx)
	select {
	case sig := <-sigReceived:
		logger.Printf("[bridge] %v recebido; aguardando %d execução(ões) em andamento", sig, app.RunningCount())
		deadline := time.Now().Add(240 * time.Second)
		for app.RunningCount() > 0 && time.Now().Before(deadline) {
			time.Sleep(time.Second)
		}
		if app.RunningCount() > 0 {
			logger.Printf("[bridge] saindo com %d execução(ões) ativa(s)", app.RunningCount())
		} else {
			logger.Printf("[bridge] saindo limpo")
		}
		return 0
	default:
	}

	if runErr != nil {
		logger.Printf("[bridge] %v", runErr)
		return 1
	}
	return 0
}
