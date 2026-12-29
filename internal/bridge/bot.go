package bridge

import (
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"opencode-telegram/internal/opencode"
	"opencode-telegram/internal/telegram"
)

const helpText = `🤖 OpenCode via Telegram

Manda sua mensagem e eu executo no OpenCode (auto-aprovado).

/tab — lista as sessões/abas abertas e seus assuntos
/tab <n> — passa a conversar naquela sessão
/tab new — começa uma sessão nova
/new — começa uma sessão nova
/status — mostra sessão atual, modelo e diretório
/model <provedor/modelo|texto> — troca o modelo (ex: opencode-go/deepseek-v4-pro ou /model deepseek pro)
/model list — lista os modelos disponíveis
/agents [n|id|default] — lista/troca o agente primário (build, plan, …)
/cwd <caminho> — troca o diretório de trabalho
/ls [caminho] — lista os subdiretórios do diretório atual
/cd <n|..|caminho> — entra em um diretório (n = número do /ls)
/stop — cancela a execução em andamento
/usage — mostra o uso do plano OpenCode Go (5h, semanal, mensal)
/git <status|diff|log|show|branch|switch|add|commit> — git local sem gastar tokens (/git help)
/help — esta ajuda`

type bubble struct {
	tgIDs []int64
	text  string
}

// sendQueue serializes Telegram sends so bubbles keep their order.
type sendQueue struct {
	jobs chan func()
	done chan struct{}
}

func newSendQueue() *sendQueue {
	queue := &sendQueue{jobs: make(chan func(), 1024), done: make(chan struct{})}
	go func() {
		defer close(queue.done)
		for fn := range queue.jobs {
			fn()
		}
	}()
	return queue
}

func (q *sendQueue) enqueue(fn func()) { q.jobs <- fn }
func (q *sendQueue) wait()             { close(q.jobs); <-q.done }

func (a *App) handleMessage(msg *telegram.Message) {
	chatID := strconv.FormatInt(msg.Chat.ID, 10)
	text := strings.TrimSpace(msg.Text)
	if text == "" {
		text = strings.TrimSpace(msg.Caption)
	}

	userID := ""
	if msg.From != nil {
		userID = strconv.FormatInt(msg.From.ID, 10)
	}
	if len(a.cfg.AllowedUsers) > 0 && !containsStr(a.cfg.AllowedUsers, userID) {
		a.logf("[chat %s] blocked user %s", chatID, userID)
		a.tg.SendMessage(chatID, "⛔ Você não está autorizado a usar este bot.", nil)
		return
	}

	// Collect any incoming files (photo, document, audio, voice).
	var files []string
	if len(msg.Photo) > 0 {
		if path, err := a.tg.DownloadFile(msg.Photo[len(msg.Photo)-1].FileID); err == nil {
			files = append(files, path)
		} else {
			a.logf("download falhou: %v", err)
		}
	}
	for _, ref := range []*telegram.FileRef{msg.Document, msg.Audio, msg.Voice} {
		if ref != nil && ref.FileID != "" {
			if path, err := a.tg.DownloadFile(ref.FileID); err == nil {
				files = append(files, path)
			} else {
				a.logf("download falhou: %v", err)
			}
		}
	}

	if text == "" && len(files) == 0 {
		a.tg.SendMessage(chatID, "Por enquanto eu entendo texto, fotos, documentos e áudios. 🙂", nil)
		return
	}

	if strings.HasPrefix(text, "/") {
		if a.handleCommand(chatID, text) {
			return
		}
	}

	if a.running.IsRunning(chatID) {
		a.tg.SendMessage(chatID, "⏳ Já estou processando algo. Use /stop para cancelar.", nil)
		return
	}

	prompt := text
	if prompt == "" {
		prompt = "Analise o(s) arquivo(s) que enviei."
	}

	a.tg.SendChatAction(chatID, "typing")
	placeholderID, _ := a.tg.SendMessage(chatID, "⏳ Trabalhando...", nil)

	typingStop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(4 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				a.tg.SendChatAction(chatID, "typing")
			case <-typingStop:
				return
			}
		}
	}()
	defer close(typingStop)

	bubbles := map[string]*bubble{}
	anyText := false

	sendPart := func(partID, raw string) {
		body := strings.TrimSpace(raw)
		if body == "" {
			return
		}
		anyText = true
		existing, ok := bubbles[partID]
		if !ok {
			chunks := telegram.RenderTelegramChunks(body, a.cfg.MaxChars)
			var tgIDs []int64
			if placeholderID != 0 {
				tgIDs = append(tgIDs, placeholderID)
				a.tg.EditMessageHTML(chatID, placeholderID, chunks[0])
				placeholderID = 0
			} else {
				id, _ := a.tg.SendMessageHTML(chatID, chunks[0])
				tgIDs = append(tgIDs, id)
			}
			for i := 1; i < len(chunks); i++ {
				id, _ := a.tg.SendMessageHTML(chatID, chunks[i])
				tgIDs = append(tgIDs, id)
			}
			bubbles[partID] = &bubble{tgIDs: tgIDs, text: body}
			return
		}
		if existing.text == body {
			return
		}
		existing.text = body
		chunks := telegram.RenderTelegramChunks(body, a.cfg.MaxChars)
		for i := 0; i < len(chunks); i++ {
			if i < len(existing.tgIDs) {
				a.tg.EditMessageHTML(chatID, existing.tgIDs[i], chunks[i])
			} else {
				id, _ := a.tg.SendMessageHTML(chatID, chunks[i])
				existing.tgIDs = append(existing.tgIDs, id)
			}
		}
	}

	lastStatus := "⏳ Trabalhando..."
	showStatus := func(status string) {
		if placeholderID == 0 || status == lastStatus {
			return
		}
		lastStatus = status
		a.tg.EditMessageText(chatID, placeholderID, status)
	}

	finishPlaceholder := func(message string) {
		if placeholderID != 0 {
			a.tg.EditMessageText(chatID, placeholderID, truncateRunes(message, a.cfg.MaxChars))
			placeholderID = 0
		} else {
			a.tg.SendMessage(chatID, message, nil)
		}
	}

	queue := newSendQueue()
	onEvent := func(event opencode.Event) {
		switch event.Kind {
		case "text":
			partID, text := event.PartID, event.Text
			queue.enqueue(func() { sendPart(partID, text) })
		case "diff":
			files := event.Files
			queue.enqueue(func() {
				for _, file := range files {
					a.tg.SendDiff(chatID, telegram.DiffFile{
						File:      file.File,
						Path:      file.Path,
						Patch:     file.Patch,
						Additions: file.Additions,
						Deletions: file.Deletions,
					})
				}
			})
		case "tool":
			tool := event.Tool
			queue.enqueue(func() { showStatus("🔧 " + tool + "...") })
		}
	}

	result := a.runOpencode(chatID, prompt, files, onEvent)
	queue.wait()

	if result.OK {
		if !anyText {
			body := strings.TrimSpace(result.Text)
			if body == "" {
				body = "(sem resposta)"
			}
			chunks := telegram.RenderTelegramChunks(body, a.cfg.MaxChars)
			if placeholderID != 0 {
				a.tg.EditMessageHTML(chatID, placeholderID, chunks[0])
				placeholderID = 0
			} else {
				a.tg.SendMessageHTML(chatID, chunks[0])
			}
			for i := 1; i < len(chunks); i++ {
				a.tg.SendMessageHTML(chatID, chunks[i])
			}
		}

		chat := a.stateSnapshot(chatID)
		cwd := chat.Cwd
		if cwd == "" {
			cwd = a.cfg.Cwd
		}
		images, docs := telegram.ExtractAttachments(result.Text, cwd)
		if len(images) > 0 || len(docs) > 0 {
			a.tg.SendChatAction(chatID, "upload_photo")
			for _, image := range images {
				a.tg.SendFile(chatID, image, false, filepath.Base(image))
			}
			for _, doc := range docs {
				a.tg.SendFile(chatID, doc, true, filepath.Base(doc))
			}
		}
	} else {
		finishPlaceholder("❌ " + result.Err)
	}
}

// runOpencode resolves chat state, enforces the session/directory invariant and
// executes OpenCode without giving the integration access to application state.
func (a *App) runOpencode(chatID, text string, files []string, onEvent func(opencode.Event)) opencode.Result {
	chat := a.stateSnapshot(chatID)
	cwd := chat.Cwd
	if cwd == "" {
		cwd = a.cfg.Cwd
	}

	sessionID := chat.SessionID
	if sessionID != "" {
		sessionCwd := chat.SessionCwd
		if sessionCwd == "" {
			if dir, ok := a.oc.SessionDirectory(sessionID); ok {
				sessionCwd = dir
				a.mutateState(chatID, func(state *ChatState) { state.SessionCwd = dir })
			}
		}
		if sessionCwd == "" || sessionCwd != cwd {
			a.logf("[chat %s] sessão %s é de %s, cwd agora é %s → iniciando sessão nova", chatID, sessionID, sessionCwd, cwd)
			sessionID = ""
			a.mutateState(chatID, func(state *ChatState) {
				state.SessionID = ""
				state.SessionCwd = ""
				state.UpdatedAt = time.Now().UnixMilli()
			})
		}
	}

	model := chat.Model
	if model == "" {
		model = a.cfg.Model
	}
	agent := chat.Agent
	if agent == "" {
		agent = a.cfg.Agent
	}
	opts := opencode.RunOptions{
		Prompt:    text,
		Files:     files,
		Cwd:       cwd,
		Model:     model,
		Agent:     agent,
		SessionID: sessionID,
	}
	a.logf("[chat %s] opencode run --format json --auto <prompt %dch>", chatID, len(text))

	ctx, cancel := context.WithCancel(context.Background())
	a.running.Set(chatID, cancel)
	defer a.running.Clear(chatID)
	result := a.oc.Run(ctx, opts, onEvent)

	if result.SessionID != "" && result.SessionID != chat.SessionID {
		a.mutateState(chatID, func(state *ChatState) {
			state.SessionID = result.SessionID
			state.SessionCwd = cwd
			state.UpdatedAt = time.Now().UnixMilli()
		})
	}
	return result
}
