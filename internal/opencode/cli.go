// Package opencode integrates the application with the OpenCode CLI and API.
package opencode

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// Client contains only OpenCode connection settings. Application state and
// Telegram concerns deliberately stay outside this package.
type Client struct {
	Bin           string
	Cwd           string
	UsageEndpoint string
	HTTPClient    *http.Client
	Logf          func(string, ...any)
}

func NewClient(bin, cwd string) *Client {
	return &Client{
		Bin:           bin,
		Cwd:           cwd,
		UsageEndpoint: defaultGoUsageEndpoint,
		HTTPClient:    &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *Client) logf(format string, args ...any) {
	if c.Logf != nil {
		c.Logf(format, args...)
	}
}

type cliResult struct {
	code int
	out  string
	err  string
}

func (c *Client) runCLI(args []string, timeout time.Duration) cliResult {
	cmd := exec.Command(c.Bin, args...)
	cmd.Dir = c.Cwd
	cmd.Env = os.Environ()

	var out, errb strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &errb

	timer := time.AfterFunc(timeout, func() {
		if cmd.Process != nil {
			_ = cmd.Process.Signal(syscall.SIGTERM)
		}
	})
	runErr := cmd.Run()
	timer.Stop()

	code := 0
	if runErr != nil {
		var ee *exec.ExitError
		if errors.As(runErr, &ee) {
			code = ee.ExitCode()
		} else {
			code = -1
		}
	}
	return cliResult{code: code, out: out.String(), err: errb.String()}
}

// Models returns the provider/model IDs printed by `opencode models`.
func (c *Client) Models() ([]string, error) {
	res := c.runCLI([]string{"models"}, 30*time.Second)
	if res.code != 0 && strings.TrimSpace(res.out) == "" {
		return nil, fmt.Errorf("opencode models falhou: %s", strings.TrimSpace(res.err))
	}
	var models []string
	for _, line := range strings.Split(res.out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.Contains(line, "/") {
			continue
		}
		models = append(models, line)
	}
	if len(models) == 0 {
		return nil, fmt.Errorf("nenhum modelo encontrado")
	}
	return models, nil
}

// AgentInfo is the subset of OpenCode agent metadata used by the bridge.
type AgentInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Mode        string `json:"mode"`
	Hidden      bool   `json:"hidden"`
	Description string `json:"description"`
}

// Agents returns all agents exposed by the running OpenCode server. Filtering
// visible primary agents is an application decision made by package bridge.
func (c *Client) Agents() ([]AgentInfo, error) {
	res := c.runCLI([]string{"api", "get", "/api/agent"}, 30*time.Second)
	if res.code != 0 && strings.TrimSpace(res.out) == "" {
		return nil, fmt.Errorf("opencode api agent falhou: %s", strings.TrimSpace(res.err))
	}
	var resp struct {
		Data []AgentInfo `json:"data"`
	}
	if err := json.Unmarshal([]byte(res.out), &resp); err != nil {
		return nil, fmt.Errorf("resposta inválida de agentes: %v", err)
	}
	return resp.Data, nil
}
