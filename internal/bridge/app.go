// Package bridge coordinates Telegram, OpenCode and per-chat application state.
package bridge

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"opencode-telegram/internal/opencode"
	"opencode-telegram/internal/telegram"
)

// TelegramClient is the transport surface consumed by the application.
type TelegramClient interface {
	GetMe(context.Context, time.Duration) (telegram.Me, error)
	GetUpdates(context.Context, int64, time.Duration) ([]telegram.Update, error)
	SendMessage(string, string, map[string]any) (int64, bool)
	SendMessageHTML(string, string) (int64, bool)
	EditMessageText(string, int64, string) bool
	EditMessageHTML(string, int64, string) bool
	SendChatAction(string, string)
	SendFile(string, string, bool, string) bool
	SendDiff(string, telegram.DiffFile)
	DownloadFile(string) (string, error)
}

// OpenCodeClient is the OpenCode surface consumed by the application.
type OpenCodeClient interface {
	Run(context.Context, opencode.RunOptions, func(opencode.Event)) opencode.Result
	SessionDirectory(string) (string, bool)
	ListSessions(int) ([]opencode.Session, map[string]bool)
	Models() ([]string, error)
	Agents() ([]opencode.AgentInfo, error)
	Usage() (*opencode.UsageResponse, error)
}

// App owns dependencies and mutable runtime state that were previously global.
type App struct {
	cfg     Config
	state   *Store
	tg      TelegramClient
	oc      OpenCodeClient
	running *ProcessRegistry
	log     func(string, ...any)
	lastOK  atomic.Int64

	agentsMu   sync.Mutex
	agentsData agentsCacheEntry

	modelListMu    sync.Mutex
	modelListData  modelListEntry
	modelPickMu    sync.Mutex
	modelPickCache map[string][]string

	tabCacheMu sync.Mutex
	tabCache   map[string]tabCacheEntry
	lsCacheMu  sync.Mutex
	lsCache    map[string]lsCacheEntry
}

func NewApp(cfg Config, store *Store, tg TelegramClient, oc OpenCodeClient, logf func(string, ...any)) *App {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	app := &App{
		cfg:            cfg,
		state:          store,
		tg:             tg,
		oc:             oc,
		running:        NewProcessRegistry(),
		log:            logf,
		modelPickCache: map[string][]string{},
		tabCache:       map[string]tabCacheEntry{},
		lsCache:        map[string]lsCacheEntry{},
	}
	app.lastOK.Store(time.Now().UnixMilli())
	return app
}

func (a *App) logf(format string, args ...any) {
	a.log(format, args...)
}

func (a *App) stateSnapshot(chatID string) ChatState {
	return a.state.Snapshot(chatID)
}

func (a *App) mutateState(chatID string, fn func(*ChatState)) {
	if err := a.state.Mutate(chatID, fn); err != nil {
		a.logf("state save failed: %v", err)
	}
}

func (a *App) RunningCount() int {
	return a.running.Count()
}

func containsStr(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func truncateRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}
