package opencode

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// DiffFile describes files changed by an OpenCode tool event.
type DiffFile struct {
	File      string `json:"file"`
	Path      string `json:"path"`
	Patch     string `json:"patch"`
	Additions *int   `json:"additions"`
	Deletions *int   `json:"deletions"`
}

// Event is a transport-neutral notification emitted while OpenCode runs.
type Event struct {
	Kind      string
	Text      string
	PartID    string
	Files     []DiffFile
	Tool      string
	SessionID string
}

// Result is the final outcome of an OpenCode execution.
type Result struct {
	OK        bool
	Text      string
	SessionID string
	Stderr    string
	Err       string
}

// RunOptions contains every per-chat choice needed for one execution.
type RunOptions struct {
	Prompt    string
	Files     []string
	Cwd       string
	Model     string
	Agent     string
	SessionID string
}

type opencodeEvent struct {
	Type      string `json:"type"`
	SessionID string `json:"sessionID"`
	Part      struct {
		Type      string `json:"type"`
		Text      string `json:"text"`
		ID        string `json:"id"`
		MessageID string `json:"messageID"`
		Tool      string `json:"tool"`
		Name      string `json:"name"`
		State     struct {
			Metadata *struct {
				Metadata *struct {
					Files json.RawMessage `json:"files"`
				} `json:"metadata"`
			} `json:"metadata"`
		} `json:"state"`
	} `json:"part"`
	Text string `json:"text"`
}

// Run executes `opencode run --format json --auto` and streams normalized
// events. Cancelling ctx sends SIGTERM, matching the previous /stop behavior.
func (c *Client) Run(ctx context.Context, opts RunOptions, onEvent func(Event)) Result {
	args := []string{"run", "--format", "json", "--auto"}
	if opts.Model != "" {
		args = append(args, "--model", opts.Model)
	}
	if opts.Agent != "" {
		args = append(args, "--agent", opts.Agent)
	}
	if opts.SessionID != "" {
		args = append(args, "--session", opts.SessionID)
	}
	for _, file := range opts.Files {
		args = append(args, "--file", file)
	}

	cmd := exec.CommandContext(ctx, c.Bin, args...)
	cmd.Dir = opts.Cwd
	cmd.Env = os.Environ()
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return os.ErrProcessDone
		}
		return cmd.Process.Signal(syscall.SIGTERM)
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return Result{Err: "falha ao executar opencode: " + err.Error()}
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return Result{Err: "falha ao executar opencode: " + err.Error()}
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return Result{Err: "falha ao executar opencode: " + err.Error()}
	}
	if err := cmd.Start(); err != nil {
		return Result{Err: "falha ao executar opencode: " + err.Error()}
	}

	go func() {
		_, _ = io.WriteString(stdin, opts.Prompt)
		_ = stdin.Close()
	}()

	stderrCh := make(chan string, 1)
	go func() {
		var stderr strings.Builder
		_, _ = io.Copy(&stderr, stderrPipe)
		stderrCh <- stderr.String()
	}()

	if onEvent == nil {
		onEvent = func(Event) {}
	}
	res := Result{OK: true, SessionID: opts.SessionID}
	var finalText strings.Builder

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 64*1024), 64*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || line[0] != '{' {
			continue
		}
		var ev opencodeEvent
		if json.Unmarshal([]byte(line), &ev) != nil {
			continue
		}
		processEvent(ev, &res, &finalText, onEvent)
	}
	if err := scanner.Err(); err != nil {
		c.logf("opencode stdout scan: %v", err)
	}

	res.Text = strings.TrimSpace(finalText.String())
	waitErr := cmd.Wait()
	res.Stderr = <-stderrCh

	if waitErr != nil {
		code := -1
		var ee *exec.ExitError
		if errors.As(waitErr, &ee) {
			code = ee.ExitCode()
		}
		if code != 0 && res.Text == "" {
			lines := strings.Split(strings.TrimSpace(res.Stderr), "\n")
			if len(lines) > 4 {
				lines = lines[len(lines)-4:]
			}
			res.OK = false
			res.Err = fmt.Sprintf("opencode saiu com código %d\n%s", code, strings.Join(lines, "\n"))
		}
	}
	return res
}

// processEvent converts one wire event into user-facing events and final text.
func processEvent(ev opencodeEvent, res *Result, finalText *strings.Builder, onEvent func(Event)) {
	if ev.SessionID != "" {
		res.SessionID = ev.SessionID
	}
	switch {
	case ev.Type == "text" && ev.Part.Type == "text" && ev.Part.Text != "":
		if finalText.Len() > 0 {
			finalText.WriteString("\n\n")
		}
		finalText.WriteString(ev.Part.Text)
		partID := ev.Part.ID
		if partID == "" {
			partID = fmt.Sprintf("%s:%d", ev.Part.MessageID, finalText.Len())
		}
		onEvent(Event{Kind: "text", Text: ev.Part.Text, PartID: partID, SessionID: res.SessionID})
	case ev.Type == "tool_use" && ev.Part.Type == "tool":
		var changed []DiffFile
		if ev.Part.State.Metadata != nil && ev.Part.State.Metadata.Metadata != nil {
			_ = json.Unmarshal(ev.Part.State.Metadata.Metadata.Files, &changed)
		}
		if len(changed) > 0 {
			onEvent(Event{Kind: "diff", Files: changed, SessionID: res.SessionID})
		}
		tool := ev.Part.Tool
		if tool == "" {
			tool = ev.Part.Name
		}
		if tool == "" {
			tool = "tool"
		}
		onEvent(Event{Kind: "tool", Tool: tool, SessionID: res.SessionID})
	case ev.Type == "text" && ev.Text != "":
		finalText.WriteString(ev.Text)
	}
}
