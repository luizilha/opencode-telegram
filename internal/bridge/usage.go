package bridge

import (
	"fmt"
	"math"
	"strings"
	"time"

	"opencode-telegram/internal/opencode"
)

// Aliases keep the formatting tests independent from credential/HTTP details.
type usageWindow = opencode.UsageWindow
type goUsageResponse = opencode.UsageResponse

func clampPercent(percent float64) int {
	n := int(math.Round(percent))
	if n < 0 {
		return 0
	}
	if n > 100 {
		return 100
	}
	return n
}

const usageBarLen = 20

func usageBar(percent int) string {
	p := clampPercent(float64(percent))
	filled := int(math.Round(float64(p) / 100 * usageBarLen))
	if filled < 0 {
		filled = 0
	}
	if filled > usageBarLen {
		filled = usageBarLen
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", usageBarLen-filled)
}

func formatResetFrom(resetsAt string, now time.Time) string {
	if resetsAt == "" {
		return ""
	}
	timestamp, err := time.Parse(time.RFC3339, resetsAt)
	if err != nil {
		return resetsAt
	}
	duration := timestamp.Sub(now)
	if duration <= 0 {
		return "agora"
	}
	if duration < time.Hour {
		return fmt.Sprintf("em %dm", int(duration.Minutes()))
	}
	if duration < 24*time.Hour {
		return fmt.Sprintf("em %dh%02dm", int(duration.Hours()), int(duration.Minutes())%60)
	}
	days := int(duration.Hours()) / 24
	hours := int(duration.Hours()) % 24
	if hours == 0 {
		return fmt.Sprintf("em %dd", days)
	}
	return fmt.Sprintf("em %dd %dh", days, hours)
}

func formatReset(resetsAt string) string {
	return formatResetFrom(resetsAt, time.Now())
}

func buildUsageMessage(usage *goUsageResponse) string {
	return buildUsageMessageAt(usage, time.Now())
}

func buildUsageMessageAt(usage *goUsageResponse, now time.Time) string {
	windows := []struct {
		label  string
		window usageWindow
	}{
		{"5-hour", usage.Usage.Rolling},
		{"Weekly", usage.Usage.Weekly},
		{"Monthly", usage.Usage.Monthly},
	}
	var builder strings.Builder
	builder.WriteString("📊 OpenCode Go — uso do plano\n\n")
	for _, item := range windows {
		percent := clampPercent(item.window.Percent)
		fmt.Fprintf(&builder, "%-8s %s %3d%%", item.label, usageBar(percent), percent)
		if reset := formatResetFrom(item.window.ResetsAt, now); reset != "" {
			builder.WriteString(" · resets " + reset)
		}
		if item.window.Status != "" && item.window.Status != "ok" {
			builder.WriteString(" · ⛔ " + item.window.Status)
		}
		builder.WriteString("\n")
	}
	return strings.TrimRight(builder.String(), "\n")
}

func (a *App) handleUsage(chatID string) bool {
	usage, err := a.oc.Usage()
	if err != nil {
		a.logf("[chat %s] /usage: %v", chatID, err)
		a.tg.SendMessage(chatID, "❌ Não consegui buscar o uso do plano Go: "+err.Error(), nil)
		return true
	}
	a.logf("[chat %s] /usage: 5h=%.0f%% weekly=%.0f%% monthly=%.0f%%", chatID,
		usage.Usage.Rolling.Percent, usage.Usage.Weekly.Percent, usage.Usage.Monthly.Percent)
	a.tg.SendMessage(chatID, buildUsageMessage(usage), nil)
	return true
}
