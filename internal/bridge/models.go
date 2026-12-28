package bridge

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

type modelListEntry struct {
	at     time.Time
	models []string
}

// availableModels caches the OpenCode CLI result for ten minutes.
func (a *App) availableModels() ([]string, error) {
	a.modelListMu.Lock()
	cached := a.modelListData
	a.modelListMu.Unlock()
	if len(cached.models) > 0 && time.Since(cached.at) < 10*time.Minute {
		return cached.models, nil
	}

	models, err := a.oc.Models()
	if err != nil {
		return nil, err
	}
	a.modelListMu.Lock()
	a.modelListData = modelListEntry{at: time.Now(), models: models}
	a.modelListMu.Unlock()
	return models, nil
}

// matchModels matches all whitespace-separated tokens case-insensitively.
func matchModels(models []string, query string) []string {
	tokens := strings.Fields(strings.ToLower(query))
	if len(tokens) == 0 {
		return nil
	}
	var out []string
	for _, model := range models {
		lower := strings.ToLower(model)
		matches := true
		for _, token := range tokens {
			if !strings.Contains(lower, token) {
				matches = false
				break
			}
		}
		if matches {
			out = append(out, model)
		}
	}
	return out
}

func (a *App) preferredProvider(chatID string) string {
	model := a.stateSnapshot(chatID).Model
	if model == "" {
		model = a.cfg.Model
	}
	if i := strings.Index(model, "/"); i > 0 {
		return model[:i]
	}
	return ""
}

func (a *App) handleModel(chatID, arg string) bool {
	if arg == "" {
		chat := a.stateSnapshot(chatID)
		model := chat.Model
		if model == "" {
			model = a.cfg.Model
		}
		if model == "" {
			model = "(padrão)"
		}
		a.tg.SendMessage(chatID, "Modelo atual: "+model, nil)
		return true
	}

	if arg == "default" {
		a.mutateState(chatID, func(state *ChatState) { state.Model = "" })
		display := a.cfg.Model
		if display == "" {
			display = "(padrão do OpenCode)"
		}
		a.tg.SendMessage(chatID, "✅ Modelo: "+display+" (padrão)", nil)
		return true
	}

	if arg == "list" {
		models, err := a.availableModels()
		if err != nil {
			a.tg.SendMessage(chatID, "❌ Não consegui listar os modelos: "+err.Error(), nil)
			return true
		}
		a.tg.SendMessage(chatID, "🤖 Modelos disponíveis\n\n"+strings.Join(models, "\n"), nil)
		return true
	}

	// Numeric selection from the last ambiguous search.
	if n, err := strconv.Atoi(arg); err == nil {
		a.modelPickMu.Lock()
		cached := a.modelPickCache[chatID]
		a.modelPickMu.Unlock()
		if len(cached) > 0 {
			if n < 1 || n > len(cached) {
				a.tg.SendMessage(chatID, "❌ Número inválido. Mande /model <nome> de novo para listar.", nil)
				return true
			}
			chosen := cached[n-1]
			a.mutateState(chatID, func(state *ChatState) { state.Model = chosen })
			a.modelPickMu.Lock()
			delete(a.modelPickCache, chatID)
			a.modelPickMu.Unlock()
			a.tg.SendMessage(chatID, "✅ Modelo: "+chosen, nil)
			return true
		}
	}

	// Exact provider/model ID, including an optional #variant.
	if strings.Contains(arg, "/") {
		chosen := strings.Trim(arg, `"' `)
		a.mutateState(chatID, func(state *ChatState) { state.Model = chosen })
		a.tg.SendMessage(chatID, "✅ Modelo: "+chosen, nil)
		return true
	}

	query := strings.Trim(arg, `"' `)
	models, err := a.availableModels()
	if err != nil {
		a.tg.SendMessage(chatID, "❌ Não consegui listar os modelos: "+err.Error(), nil)
		return true
	}
	matches := matchModels(models, query)
	preferred := a.preferredProvider(chatID)
	sort.SliceStable(matches, func(i, j int) bool {
		pi := preferred != "" && strings.HasPrefix(matches[i], preferred+"/")
		pj := preferred != "" && strings.HasPrefix(matches[j], preferred+"/")
		if pi != pj {
			return pi
		}
		return matches[i] < matches[j]
	})

	switch len(matches) {
	case 0:
		a.tg.SendMessage(chatID, "❌ Nenhum modelo encontrado para \""+query+"\". Use /model list para ver os modelos.", nil)
	case 1:
		chosen := matches[0]
		a.mutateState(chatID, func(state *ChatState) { state.Model = chosen })
		a.modelPickMu.Lock()
		delete(a.modelPickCache, chatID)
		a.modelPickMu.Unlock()
		a.tg.SendMessage(chatID, "✅ Modelo: "+chosen, nil)
	default:
		a.modelPickMu.Lock()
		a.modelPickCache[chatID] = matches
		a.modelPickMu.Unlock()
		lines := make([]string, len(matches))
		for i, model := range matches {
			lines[i] = fmt.Sprintf("%d) %s", i+1, model)
		}
		a.tg.SendMessage(chatID, fmt.Sprintf("🔎 %d modelos encontrados para \"%s\":\n\n%s\n\nUse /model <n> para escolher.", len(matches), query, strings.Join(lines, "\n")), nil)
	}
	return true
}
