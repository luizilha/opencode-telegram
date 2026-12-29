package bridge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"opencode-telegram/internal/telegram"
)

const (
	gitTimeout        = 30 * time.Second
	maxGitOutputRunes = 12000
	gitDefaultLog     = 10
	gitMaxLog         = 50
)

const gitHelpText = `🔧 Git local (não chama o OpenCode nem gasta tokens do modelo)

/git status — estado do repositório
/git diff [--staged] [--stat] [caminho] — mostra as diferenças
/git log [n] — últimos commits (padrão 10, máximo 50)
/git show [ref] — detalhes de um commit (padrão HEAD)
/git branch — lista branches locais
/git switch <branch> — troca de branch
/git add <caminho|.> — prepara arquivos (all ou -A prepara tudo)
/git commit <mensagem> — faz commit do que está preparado`

// buildGitArgs translates the allowlisted /git subcommands into git arguments.
// It never invokes a shell, so user input cannot inject shell syntax.
func buildGitArgs(sub, rest string) ([]string, error) {
	rest = strings.TrimSpace(rest)
	switch sub {
	case "status":
		if rest != "" {
			return nil, errors.New("use apenas /git status")
		}
		return []string{"status"}, nil
	case "diff":
		args := []string{"diff", "--no-color"}
		staged := false
		stat := false
		var paths []string
		for _, token := range strings.Fields(rest) {
			switch token {
			case "--staged", "--cached":
				staged = true
			case "--stat":
				stat = true
			default:
				if strings.HasPrefix(token, "-") {
					return nil, fmt.Errorf("opção não suportada em /git diff: %s", token)
				}
				paths = append(paths, token)
			}
		}
		if staged {
			args = append(args, "--staged")
		}
		if stat {
			args = append(args, "--stat")
		}
		if len(paths) > 0 {
			args = append(args, "--")
			args = append(args, paths...)
		}
		return args, nil
	case "log":
		n := gitDefaultLog
		if rest != "" {
			tokens := strings.Fields(rest)
			if len(tokens) != 1 {
				return nil, errors.New("use /git log [n]")
			}
			parsed, err := strconv.Atoi(tokens[0])
			if err != nil || parsed < 1 || parsed > gitMaxLog {
				return nil, fmt.Errorf("número inválido; use de 1 a %d", gitMaxLog)
			}
			n = parsed
		}
		return []string{"log", "--oneline", "--decorate", "-n", strconv.Itoa(n)}, nil
	case "show":
		ref := "HEAD"
		if rest != "" {
			tokens := strings.Fields(rest)
			if len(tokens) != 1 {
				return nil, errors.New("use /git show [ref]")
			}
			if strings.HasPrefix(tokens[0], "-") {
				return nil, fmt.Errorf("ref inválida: %s", tokens[0])
			}
			ref = tokens[0]
		}
		return []string{"show", "--no-color", "--stat", "--patch", ref}, nil
	case "branch":
		if rest != "" {
			return nil, errors.New("use /git branch sem argumentos (para trocar: /git switch <branch>)")
		}
		return []string{"branch", "-vv"}, nil
	case "switch":
		branch := strings.TrimSpace(rest)
		if branch == "" {
			return nil, errors.New("informe a branch: /git switch <branch>")
		}
		if len(strings.Fields(branch)) != 1 || strings.HasPrefix(branch, "-") {
			return nil, fmt.Errorf("branch inválida: %s", branch)
		}
		return []string{"switch", branch}, nil
	case "add":
		if rest == "" {
			return nil, errors.New("informe um caminho (use . para todos): /git add <caminho|.>")
		}
		if rest == "all" || rest == "-A" {
			return []string{"add", "-A"}, nil
		}
		var paths []string
		for _, token := range strings.Fields(rest) {
			if strings.HasPrefix(token, "-") {
				return nil, fmt.Errorf("opção não suportada em /git add: %s", token)
			}
			paths = append(paths, token)
		}
		args := []string{"add", "--"}
		return append(args, paths...), nil
	case "commit":
		if rest == "" {
			return nil, errors.New("informe a mensagem: /git commit <mensagem>")
		}
		return []string{"commit", "-m", rest}, nil
	default:
		return nil, fmt.Errorf("comando git desconhecido: %s (use /git help)", sub)
	}
}

func runGit(cwd string, args []string, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", append([]string{"--no-pager"}, args...)...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(),
		"GIT_TERMINAL_PROMPT=0",
		"GIT_PAGER=cat",
		"PAGER=cat",
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	runErr := cmd.Run()
	if runErr != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("git demorou mais de %s", timeout)
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			msg = runErr.Error()
		}
		return "", errors.New(msg)
	}

	out := strings.TrimSpace(stdout.String())
	errOut := strings.TrimSpace(stderr.String())
	switch {
	case out == "":
		return errOut, nil
	case errOut == "":
		return out, nil
	default:
		return out + "\n" + errOut, nil
	}
}

func truncateGitOutput(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	suffix := "\n… (saída truncada)"
	suffixLen := len([]rune(suffix))
	if max <= suffixLen {
		return string(runes[:max])
	}
	return strings.TrimRight(string(runes[:max-suffixLen]), "\n") + suffix
}

func gitEmptyMessage(sub string) string {
	switch sub {
	case "diff":
		return "(sem diferenças)"
	case "status":
		return "(árvore limpa)"
	case "log":
		return "(sem commits)"
	case "branch":
		return "(sem branches)"
	case "add":
		return "✅ Arquivos preparados."
	default:
		return "(sem saída)"
	}
}

// gitStatusFragments converts the full `git status` output into Telegram HTML
// fragments, keeping the terminal structure while highlighting file paths.
func gitStatusFragments(raw string) []string {
	esc := telegram.EscapeHTML
	lines := strings.Split(strings.TrimRight(raw, "\n"), "\n")
	fragments := make([]string, 0, len(lines))
	section := ""
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			fragments = append(fragments, "")
			continue
		}

		indented := strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
		if !indented && strings.HasSuffix(trimmed, ":") {
			section = trimmed
			icon := "▸"
			switch section {
			case "Changes to be committed:":
				icon = "✅"
			case "Changes not staged for commit:":
				icon = "🟠"
			case "Untracked files:":
				icon = "➕"
			case "Unmerged paths:":
				icon = "⚠️"
			case "Ignored files:":
				icon = "🙈"
			}
			fragments = append(fragments, icon+" <b>"+esc(trimmed)+"</b>")
			continue
		}

		if section == "" {
			if strings.HasPrefix(line, "On branch ") || strings.HasPrefix(line, "HEAD detached") ||
				strings.HasPrefix(line, "Not currently on any branch") {
				fragments = append(fragments, "🌿 <b>"+esc(line)+"</b>")
			} else {
				fragments = append(fragments, "<i>"+esc(line)+"</i>")
			}
			continue
		}

		if strings.HasPrefix(trimmed, "(use ") || strings.HasPrefix(trimmed, "(no changes") ||
			strings.HasPrefix(trimmed, "no changes") || strings.HasPrefix(trimmed, "nothing to commit") {
			fragments = append(fragments, "  <i>"+esc(trimmed)+"</i>")
			continue
		}

		if section == "Untracked files:" || section == "Ignored files:" {
			fragments = append(fragments, "  <code>"+esc(trimmed)+"</code>")
			continue
		}

		if label, path, ok := strings.Cut(trimmed, ":"); ok && path != "" {
			label = strings.TrimSpace(label) + ":"
			path = strings.TrimSpace(path)
			icon := ""
			switch label {
			case "modified:":
				icon = "✏️ "
			case "new file:":
				icon = "🆕 "
			case "deleted:":
				icon = "🗑️ "
			case "renamed:":
				icon = "↪️ "
			case "copied:":
				icon = "📋 "
			case "typechange:":
				icon = "🔀 "
			}
			fragments = append(fragments, "  "+icon+"<b>"+esc(label)+"</b>   <code>"+esc(path)+"</code>")
			continue
		}

		fragments = append(fragments, "  "+esc(line))
	}
	return fragments
}

func chunkHTMLFragments(fragments []string, limit int) []string {
	if limit <= 0 {
		limit = 3900
	}
	var chunks []string
	var cur strings.Builder
	curLen := 0
	for _, fragment := range fragments {
		fl := utf8.RuneCountInString(fragment)
		if curLen > 0 && curLen+1+fl > limit {
			chunks = append(chunks, cur.String())
			cur.Reset()
			curLen = 0
		}
		if curLen > 0 {
			cur.WriteByte('\n')
			curLen++
		}
		cur.WriteString(fragment)
		curLen += fl
	}
	if curLen > 0 {
		chunks = append(chunks, cur.String())
	}
	if len(chunks) == 0 {
		chunks = []string{""}
	}
	return chunks
}

type gitDiffFile struct {
	path  string
	patch string
}

// splitGitDiffFiles separates a unified patch into one entry per file.
func splitGitDiffFiles(patch string) []gitDiffFile {
	lines := strings.Split(strings.TrimRight(patch, "\n"), "\n")
	var starts []int
	for i, line := range lines {
		if strings.HasPrefix(line, "diff --git ") {
			starts = append(starts, i)
		}
	}
	if len(starts) == 0 {
		return nil
	}
	files := make([]gitDiffFile, 0, len(starts))
	for i, start := range starts {
		end := len(lines)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		section := lines[start:end]
		files = append(files, gitDiffFile{
			path:  gitDiffPath(section),
			patch: strings.Join(section, "\n"),
		})
	}
	return files
}

func gitDiffPath(section []string) string {
	var fromPath, toPath string
	for _, line := range section {
		switch {
		case strings.HasPrefix(line, "--- "):
			fromPath = strings.TrimPrefix(line, "--- ")
			fromPath = strings.TrimPrefix(fromPath, "a/")
		case strings.HasPrefix(line, "+++ "):
			toPath = strings.TrimPrefix(line, "+++ ")
			toPath = strings.TrimPrefix(toPath, "b/")
		}
	}
	if toPath != "" && toPath != "/dev/null" {
		return toPath
	}
	if fromPath != "" && fromPath != "/dev/null" {
		return fromPath
	}
	header := strings.TrimSpace(strings.TrimPrefix(section[0], "diff --git "))
	if _, after, ok := strings.Cut(header, " b/"); ok {
		return after
	}
	return header
}

func (a *App) sendGitStatus(chatID, out string) {
	if strings.TrimSpace(out) == "" {
		a.tg.SendMessage(chatID, gitEmptyMessage("status"), nil)
		return
	}
	for _, chunk := range chunkHTMLFragments(gitStatusFragments(out), a.cfg.MaxChars) {
		a.tg.SendMessageHTML(chatID, chunk)
	}
}

func (a *App) sendGitDiff(chatID, out string, statOnly bool) {
	if strings.TrimSpace(out) == "" {
		a.tg.SendMessage(chatID, gitEmptyMessage("diff"), nil)
		return
	}
	if statOnly {
		for _, chunk := range telegram.RenderCodeChunks(truncateGitOutput(out, maxGitOutputRunes), "", a.cfg.MaxChars) {
			a.tg.SendMessageHTML(chatID, chunk)
		}
		return
	}
	files := splitGitDiffFiles(out)
	if len(files) == 0 {
		for _, chunk := range telegram.RenderCodeChunks(truncateGitOutput(out, maxGitOutputRunes), "diff", a.cfg.MaxChars) {
			a.tg.SendMessageHTML(chatID, chunk)
		}
		return
	}
	for _, file := range files {
		patch := truncateGitOutput(file.patch, maxGitOutputRunes)
		header := "📄 <code>" + telegram.EscapeHTML(file.path) + "</code>"
		limit := a.cfg.MaxChars
		if limit <= 0 {
			limit = 3900
		}
		available := limit - utf8.RuneCountInString(header) - 1
		if available < 200 {
			available = 200
		}
		chunks := telegram.RenderCodeChunks(patch, "diff", available)
		a.tg.SendMessageHTML(chatID, header+"\n"+chunks[0])
		for _, chunk := range chunks[1:] {
			a.tg.SendMessageHTML(chatID, chunk)
		}
	}
}

func (a *App) handleGit(chatID, arg string) bool {
	fields := strings.Fields(arg)
	sub := ""
	if len(fields) > 0 {
		sub = strings.ToLower(fields[0])
	}
	rest := ""
	if len(fields) > 1 {
		rest = strings.Join(fields[1:], " ")
	}
	if sub == "" || sub == "help" || sub == "-h" || sub == "--help" {
		a.tg.SendMessage(chatID, gitHelpText, nil)
		return true
	}

	args, err := buildGitArgs(sub, rest)
	if err != nil {
		a.tg.SendMessage(chatID, "❌ "+err.Error(), nil)
		return true
	}

	cwd := a.chatCwd(chatID)
	a.logf("[chat %s] /git %s", chatID, sub)
	out, err := runGit(cwd, args, gitTimeout)
	if err != nil {
		a.tg.SendMessage(chatID, "❌ git falhou: "+err.Error(), nil)
		return true
	}
	switch sub {
	case "status":
		a.sendGitStatus(chatID, out)
		return true
	case "diff":
		a.sendGitDiff(chatID, out, strings.Contains(" "+rest+" ", " --stat "))
		return true
	}
	if out == "" {
		out = gitEmptyMessage(sub)
	}
	out = truncateGitOutput(out, maxGitOutputRunes)
	a.tg.SendMessage(chatID, out, nil)
	return true
}
