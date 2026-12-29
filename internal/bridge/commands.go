package bridge

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type tabItem struct {
	id        string
	title     string
	directory string
	running   bool
}

type tabCacheEntry struct {
	at    time.Time
	items []tabItem
}

func (a *App) handleCommand(chatID, text string) bool {
	parts := strings.Fields(text)
	cmd := ""
	arg := ""
	if len(parts) > 0 {
		cmd = strings.ToLower(parts[0])
	}
	if len(parts) > 1 {
		arg = strings.Join(parts[1:], " ")
	}

	switch cmd {
	case "/start", "/help":
		a.tg.SendMessage(chatID, helpText, nil)
		return true
	case "/new":
		a.mutateState(chatID, func(state *ChatState) {
			state.SessionID = ""
			state.UpdatedAt = time.Now().UnixMilli()
		})
		a.tg.SendMessage(chatID, "🆕 Sessão nova. Manda a próxima mensagem.", nil)
		return true
	case "/tab":
		return a.handleTab(chatID, arg)
	case "/status":
		chat := a.stateSnapshot(chatID)
		session := chat.SessionID
		if session == "" {
			session = "(nova, será criada na próxima mensagem)"
		}
		model := chat.Model
		if model == "" {
			model = a.cfg.Model
		}
		if model == "" {
			model = "(padrão do OpenCode)"
		}
		agent := chat.Agent
		if agent == "" {
			agent = a.cfg.Agent
		}
		if agent == "" {
			agent = "(padrão)"
		}
		cwd := chat.Cwd
		if cwd == "" {
			cwd = a.cfg.Cwd
		}
		a.tg.SendMessage(chatID, fmt.Sprintf("Sessão: %s\nModelo: %s\nAgente: %s\nDiretório: %s", session, model, agent, cwd), nil)
		return true
	case "/model":
		return a.handleModel(chatID, arg)
	case "/agents", "/agent":
		return a.handleAgents(chatID, arg)
	case "/cwd":
		if arg == "" {
			a.tg.SendMessage(chatID, "Diretório atual: "+displayPath(a.chatCwd(chatID)), nil)
			return true
		}
		target := resolvePath(a.chatCwd(chatID), arg)
		info, err := os.Stat(target)
		if err != nil {
			a.tg.SendMessage(chatID, "❌ Caminho não existe: "+arg, nil)
			return true
		}
		if !info.IsDir() {
			a.tg.SendMessage(chatID, "❌ Não é um diretório: "+arg, nil)
			return true
		}
		reset := a.changeChatCwd(chatID, target)
		message := "✅ Diretório: " + displayPath(target)
		if reset {
			message += "\n🆕 A sessão anterior era de outro diretório; na próxima mensagem começo uma sessão nova aqui."
		}
		a.tg.SendMessage(chatID, message, nil)
		return true
	case "/stop":
		if cancel := a.running.Get(chatID); cancel != nil {
			cancel()
			a.tg.SendMessage(chatID, "🛑 Execução cancelada.", nil)
		} else {
			a.tg.SendMessage(chatID, "Nada rodando agora.", nil)
		}
		return true
	case "/ls":
		return a.handleLs(chatID, arg)
	case "/cd":
		return a.handleCd(chatID, arg)
	case "/usage":
		return a.handleUsage(chatID)
	case "/git":
		return a.handleGit(chatID, arg)
	}
	return false
}

func (a *App) handleTab(chatID, arg string) bool {
	build := func() []tabItem {
		sessions, running := a.oc.ListSessions(15)
		items := make([]tabItem, 0, len(sessions))
		for _, session := range sessions {
			dir := session.Location.Directory
			if dir == "" {
				dir = a.cfg.Cwd
			}
			title := session.Title
			if title == "" {
				title = "(sem título)"
			}
			items = append(items, tabItem{id: session.ID, title: title, directory: dir, running: running[session.ID]})
		}
		a.tabCacheMu.Lock()
		a.tabCache[chatID] = tabCacheEntry{at: time.Now(), items: items}
		a.tabCacheMu.Unlock()
		return items
	}

	if arg == "" || arg == "list" || arg == "ls" {
		a.tg.SendMessage(chatID, "⏳ Buscando sessões...", nil)
		items := build()
		if len(items) == 0 {
			a.tg.SendMessage(chatID, "Nenhuma sessão encontrada.", nil)
			return true
		}
		chat := a.stateSnapshot(chatID)
		home := os.Getenv("HOME")
		lines := make([]string, 0, len(items))
		for i, session := range items {
			current := ""
			if session.id == chat.SessionID {
				current = " ← atual"
			}
			running := ""
			if session.running {
				running = "🟢 "
			}
			dir := strings.ReplaceAll(session.directory, home, "~")
			title := truncateRunes(session.title, 70)
			lines = append(lines, fmt.Sprintf("%d) %s%s%s\n     %s", i+1, running, title, current, dir))
		}
		a.tg.SendMessage(chatID, "🗂 Sessões abertas\n\n"+strings.Join(lines, "\n")+"\n\n🟢 = rodando agora\nUse /tab <n> para continuar uma delas.", nil)
		return true
	}

	if arg == "new" {
		a.mutateState(chatID, func(state *ChatState) {
			state.SessionID = ""
			state.UpdatedAt = time.Now().UnixMilli()
		})
		a.tg.SendMessage(chatID, "🆕 Sessão nova. Manda a próxima mensagem.", nil)
		return true
	}

	a.tabCacheMu.Lock()
	cached, ok := a.tabCache[chatID]
	a.tabCacheMu.Unlock()
	if !ok || time.Since(cached.at) > 10*time.Minute {
		build()
		a.tabCacheMu.Lock()
		cached = a.tabCache[chatID]
		a.tabCacheMu.Unlock()
	}

	n, err := strconv.Atoi(arg)
	var item *tabItem
	if err == nil && n >= 1 && n <= len(cached.items) {
		selected := cached.items[n-1]
		item = &selected
	}
	if item == nil {
		a.tg.SendMessage(chatID, "❌ Número inválido. Mande /tab para listar as sessões.", nil)
		return true
	}

	a.mutateState(chatID, func(state *ChatState) {
		state.SessionID = item.id
		state.SessionCwd = item.directory
		state.Cwd = item.directory
		state.UpdatedAt = time.Now().UnixMilli()
	})
	a.tg.SendMessage(chatID, "✅ Agora nesta sessão:\n"+item.title+"\n"+item.directory, nil)
	return true
}

// ---------- directory browsing ----------

type lsCacheEntry struct {
	at   time.Time
	dirs []string
}

func (a *App) chatCwd(chatID string) string {
	cwd := a.stateSnapshot(chatID).Cwd
	if cwd == "" {
		cwd = a.cfg.Cwd
	}
	return cwd
}

// changeChatCwd updates the chat directory and clears a session owned by a
// different directory. It returns true when the session was reset.
func (a *App) changeChatCwd(chatID, target string) bool {
	chat := a.stateSnapshot(chatID)
	reset := false
	if chat.SessionID != "" {
		sessionCwd := chat.SessionCwd
		if sessionCwd == "" {
			if dir, ok := a.oc.SessionDirectory(chat.SessionID); ok {
				sessionCwd = dir
			}
		}
		if sessionCwd != target {
			reset = true
		}
	}
	a.mutateState(chatID, func(state *ChatState) {
		state.Cwd = target
		if reset {
			state.SessionID = ""
			state.SessionCwd = ""
		}
		state.UpdatedAt = time.Now().UnixMilli()
	})
	return reset
}

func resolvePath(base, path string) string {
	if path == "" {
		return base
	}
	if strings.HasPrefix(path, "~") {
		path = os.Getenv("HOME") + path[1:]
	}
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Clean(filepath.Join(base, path))
}

func displayPath(path string) string {
	home := os.Getenv("HOME")
	if home != "" && strings.HasPrefix(path, home) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}

func (a *App) handleLs(chatID, arg string) bool {
	base := a.chatCwd(chatID)
	target := base
	if arg != "" {
		target = resolvePath(base, arg)
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		a.tg.SendMessage(chatID, "❌ Não consegui listar: "+err.Error(), nil)
		return true
	}
	var dirs []string
	for _, entry := range entries {
		full := filepath.Join(target, entry.Name())
		if info, err := os.Stat(full); err == nil && info.IsDir() {
			dirs = append(dirs, full)
		}
	}
	a.lsCacheMu.Lock()
	a.lsCache[chatID] = lsCacheEntry{at: time.Now(), dirs: dirs}
	a.lsCacheMu.Unlock()

	if len(dirs) == 0 {
		a.tg.SendMessage(chatID, "📁 "+displayPath(target)+"\n\n(nenhum subdiretório)", nil)
		return true
	}
	lines := make([]string, 0, len(dirs))
	for i, dir := range dirs {
		lines = append(lines, fmt.Sprintf("%d) %s", i+1, filepath.Base(dir)))
	}
	a.tg.SendMessage(chatID, fmt.Sprintf("📁 %s\n\n%s\n\nUse /cd <n> para entrar, ou /cd .. para subir.", displayPath(target), strings.Join(lines, "\n")), nil)
	return true
}

func (a *App) handleCd(chatID, arg string) bool {
	if arg == "" {
		a.tg.SendMessage(chatID, "Diretório atual: "+displayPath(a.chatCwd(chatID)), nil)
		return true
	}
	base := a.chatCwd(chatID)
	target := ""
	if n, err := strconv.Atoi(arg); err == nil {
		a.lsCacheMu.Lock()
		cached, ok := a.lsCache[chatID]
		a.lsCacheMu.Unlock()
		if !ok {
			a.tg.SendMessage(chatID, "❌ Mande /ls primeiro para listar os diretórios.", nil)
			return true
		}
		if n < 1 || n > len(cached.dirs) {
			a.tg.SendMessage(chatID, "❌ Número inválido. Mande /ls para listar os diretórios.", nil)
			return true
		}
		target = cached.dirs[n-1]
	} else {
		target = resolvePath(base, arg)
	}
	info, err := os.Stat(target)
	if err != nil {
		a.tg.SendMessage(chatID, "❌ Caminho não existe: "+arg, nil)
		return true
	}
	if !info.IsDir() {
		a.tg.SendMessage(chatID, "❌ Não é um diretório: "+arg, nil)
		return true
	}
	reset := a.changeChatCwd(chatID, target)
	message := "✅ Diretório: " + displayPath(target)
	if reset {
		message += "\n🆕 A sessão anterior era de outro diretório; na próxima mensagem começo uma sessão nova aqui."
	}
	a.tg.SendMessage(chatID, message, nil)
	return true
}
