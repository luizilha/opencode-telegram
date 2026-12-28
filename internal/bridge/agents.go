package bridge

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"opencode-telegram/internal/opencode"
)

// Alias kept local to the command layer and its unit tests.
type agentInfo = opencode.AgentInfo

type agentsCacheEntry struct {
	at     time.Time
	agents []agentInfo
}

// filterPrimaryAgents keeps visible primary agents, such as build and plan.
func filterPrimaryAgents(all []agentInfo) []agentInfo {
	var out []agentInfo
	for _, agent := range all {
		if agent.Mode == "primary" && !agent.Hidden {
			out = append(out, agent)
		}
	}
	return out
}

func (a *App) availableAgents() ([]agentInfo, error) {
	a.agentsMu.Lock()
	cached := a.agentsData
	a.agentsMu.Unlock()
	if len(cached.agents) > 0 && time.Since(cached.at) < 10*time.Minute {
		return cached.agents, nil
	}

	all, err := a.oc.Agents()
	if err != nil {
		return nil, err
	}
	primary := filterPrimaryAgents(all)
	if len(primary) == 0 {
		return nil, fmt.Errorf("nenhum agente primário encontrado")
	}
	a.agentsMu.Lock()
	a.agentsData = agentsCacheEntry{at: time.Now(), agents: primary}
	a.agentsMu.Unlock()
	return primary, nil
}

func (a *App) handleAgents(chatID, arg string) bool {
	agents, err := a.availableAgents()
	if err != nil {
		a.tg.SendMessage(chatID, "❌ Não consegui listar os agentes: "+err.Error(), nil)
		return true
	}
	chat := a.stateSnapshot(chatID)
	current := chat.Agent
	if current == "" {
		current = a.cfg.Agent
	}

	if arg == "" {
		lines := make([]string, 0, len(agents))
		for i, agent := range agents {
			label := agent.Name
			if label == "" {
				label = agent.ID
			}
			currentMark := ""
			if agent.ID == current {
				currentMark = " ← atual"
			}
			line := fmt.Sprintf("%d) %s (%s)%s", i+1, agent.ID, label, currentMark)
			if description := strings.TrimSpace(agent.Description); description != "" {
				line += "\n   " + truncateRunes(description, 120)
			}
			lines = append(lines, line)
		}
		hint := "Use /agents <n> para escolher."
		if current == "" {
			hint += "\nAgente atual: (padrão do OpenCode)"
		}
		a.tg.SendMessage(chatID, "🤖 Agentes\n\n"+strings.Join(lines, "\n")+"\n\n"+hint, nil)
		return true
	}

	if arg == "default" || arg == "reset" {
		a.mutateState(chatID, func(state *ChatState) { state.Agent = "" })
		a.tg.SendMessage(chatID, "✅ Agente: (padrão do OpenCode)", nil)
		return true
	}

	if n, err := strconv.Atoi(arg); err == nil {
		if n < 1 || n > len(agents) {
			a.tg.SendMessage(chatID, "❌ Número inválido. Use /agents para listar.", nil)
			return true
		}
		chosen := agents[n-1]
		a.mutateState(chatID, func(state *ChatState) { state.Agent = chosen.ID })
		a.tg.SendMessage(chatID, "✅ Agente: "+chosen.ID, nil)
		return true
	}

	query := strings.ToLower(strings.TrimSpace(arg))
	var match *agentInfo
	for i := range agents {
		agent := &agents[i]
		if strings.ToLower(agent.ID) == query || strings.ToLower(agent.Name) == query {
			match = agent
			break
		}
	}
	if match == nil {
		var candidates []agentInfo
		for _, agent := range agents {
			if strings.Contains(strings.ToLower(agent.ID), query) || strings.Contains(strings.ToLower(agent.Name), query) {
				candidates = append(candidates, agent)
			}
		}
		if len(candidates) == 1 {
			match = &candidates[0]
		}
	}
	if match == nil {
		a.tg.SendMessage(chatID, "❌ Agente não encontrado: "+arg+". Use /agents para listar.", nil)
		return true
	}
	a.mutateState(chatID, func(state *ChatState) { state.Agent = match.ID })
	a.tg.SendMessage(chatID, "✅ Agente: "+match.ID, nil)
	return true
}
