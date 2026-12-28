package opencode

import (
	"encoding/json"
	"fmt"
	"time"
)

// SessionDirectory returns the directory an OpenCode session belongs to.
func (c *Client) SessionDirectory(id string) (string, bool) {
	res := c.runCLI([]string{"api", "get", "/api/session/" + id}, 30*time.Second)
	var env struct {
		Data struct {
			Location struct {
				Directory string `json:"directory"`
			} `json:"location"`
		} `json:"data"`
	}
	if json.Unmarshal([]byte(res.out), &env) != nil || env.Data.Location.Directory == "" {
		return "", false
	}
	return env.Data.Location.Directory, true
}

// Session is the session metadata needed by /tab.
type Session struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Location struct {
		Directory string `json:"directory"`
	} `json:"location"`
}

// ListSessions returns recent sessions and the IDs currently running.
func (c *Client) ListSessions(limit int) ([]Session, map[string]bool) {
	type listResp struct {
		Data []Session `json:"data"`
	}
	type activeResp struct {
		Data map[string]struct {
			Type string `json:"type"`
		} `json:"data"`
	}

	limitArg := fmt.Sprintf("/api/session?limit=%d", limit)
	listCh := make(chan cliResult, 1)
	activeCh := make(chan cliResult, 1)
	go func() { listCh <- c.runCLI([]string{"api", "get", limitArg}, 30*time.Second) }()
	go func() { activeCh <- c.runCLI([]string{"api", "get", "/api/session/active"}, 30*time.Second) }()

	listRes := <-listCh
	activeRes := <-activeCh

	var sessions []Session
	var lr listResp
	if json.Unmarshal([]byte(listRes.out), &lr) == nil {
		sessions = lr.Data
	}

	running := map[string]bool{}
	var ar activeResp
	if json.Unmarshal([]byte(activeRes.out), &ar) == nil {
		for id, value := range ar.Data {
			if value.Type == "running" {
				running[id] = true
			}
		}
	}
	return sessions, running
}
