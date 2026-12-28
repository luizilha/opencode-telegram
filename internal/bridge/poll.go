package bridge

import (
	"context"
	"fmt"
	"time"

	"opencode-telegram/internal/telegram"
)

// Run polls Telegram until ctx is cancelled or the watchdog detects that the
// connection has been silent for more than ten minutes.
func (a *App) Run(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	a.lastOK.Store(time.Now().UnixMilli())
	watchdogErr := make(chan error, 1)
	go func() {
		if err := a.watchdog(runCtx); err != nil {
			watchdogErr <- err
			cancel()
		}
	}()

	err := a.poll(runCtx)
	select {
	case watchdog := <-watchdogErr:
		return watchdog
	default:
		return err
	}
}

func (a *App) watchdog(ctx context.Context) error {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if time.Since(time.UnixMilli(a.lastOK.Load())) > 10*time.Minute {
				return fmt.Errorf("watchdog: 10min sem contato com o Telegram, reiniciando")
			}
		}
	}
}

func waitContext(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func (a *App) poll(ctx context.Context) error {
	// Wait for network + valid token instead of dying on the first failure.
	for {
		if ctx.Err() != nil {
			return nil
		}
		me, err := a.tg.GetMe(ctx, 30*time.Second)
		if err == nil {
			a.logf("[bridge] conectado como @%s (%d); cwd=%s", me.Username, me.ID, a.cfg.Cwd)
			break
		}
		if ctx.Err() != nil {
			return nil
		}
		a.logf("getMe erro: %v", err)
		if !waitContext(ctx, 5*time.Second) {
			return nil
		}
	}

	offset := int64(0)
	for {
		if ctx.Err() != nil {
			return nil
		}
		updates, err := a.tg.GetUpdates(ctx, offset, 50*time.Second)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			a.logf("poll erro: %v", err)
			if !waitContext(ctx, 3*time.Second) {
				return nil
			}
			continue
		}
		a.lastOK.Store(time.Now().UnixMilli())

		for _, update := range updates {
			if ctx.Err() != nil {
				return nil
			}
			offset = update.UpdateID + 1
			if update.Message != nil {
				go func(message *telegram.Message) {
					defer func() {
						if recovered := recover(); recovered != nil {
							a.logf("handler panic: %v", recovered)
						}
					}()
					a.handleMessage(message)
				}(update.Message)
			}
		}
	}
}
