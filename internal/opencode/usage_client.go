package opencode

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const defaultGoUsageEndpoint = "https://opencode.ai/zen/go/v1/usage"

// UsageWindow is one rolling window returned by the OpenCode Go usage API.
type UsageWindow struct {
	Status   string  `json:"status"`
	Percent  float64 `json:"percent"`
	ResetsAt string  `json:"resetsAt"`
}

// UsageResponse contains the three usage windows displayed by /usage.
type UsageResponse struct {
	Usage struct {
		Rolling UsageWindow `json:"rolling"`
		Weekly  UsageWindow `json:"weekly"`
		Monthly UsageWindow `json:"monthly"`
	} `json:"usage"`
}

type authCredential struct {
	IntegrationID string `json:"integrationID"`
	Active        bool   `json:"active"`
	Value         struct {
		Type     string `json:"type"`
		Access   string `json:"access"`
		Key      string `json:"key"`
		Metadata struct {
			OrgID string `json:"orgID"`
		} `json:"metadata"`
	} `json:"value"`
}

func credentialToken(c *authCredential) string {
	if c.Value.Access != "" {
		return c.Value.Access
	}
	return c.Value.Key
}

// Usage obtains credentials through the OpenCode CLI and queries the Go plan.
func (c *Client) Usage() (*UsageResponse, error) {
	token, orgID, err := c.readGoCredentials()
	if err != nil {
		return nil, err
	}
	return c.fetchGoUsage(token, orgID)
}

func (c *Client) readGoCredentials() (token, orgID string, err error) {
	res := c.runCLI([]string{"auth", "export"}, 30*time.Second)
	out := strings.TrimSpace(res.out)
	if out == "" {
		msg := strings.TrimSpace(res.err)
		if msg == "" {
			msg = fmt.Sprintf("código %d", res.code)
		}
		return "", "", fmt.Errorf("opencode auth export falhou: %s", msg)
	}

	var creds []authCredential
	if err := json.Unmarshal([]byte(out), &creds); err != nil {
		// Fallback for the older auth.json map format: {provider: {key}}.
		var m map[string]struct {
			Key string `json:"key"`
		}
		if err2 := json.Unmarshal([]byte(out), &m); err2 == nil {
			for _, id := range []string{"opencode-go", "opencode"} {
				if v, ok := m[id]; ok && v.Key != "" {
					return v.Key, "", nil
				}
			}
		}
		return "", "", fmt.Errorf("auth export inválido: %v", err)
	}

	var chosen *authCredential
	for _, id := range []string{"opencode-go", "opencode"} {
		for i := range creds {
			cred := &creds[i]
			if cred.IntegrationID == id && credentialToken(cred) != "" {
				chosen = cred
				break
			}
		}
		if chosen != nil {
			break
		}
	}
	if chosen == nil {
		for i := range creds {
			if credentialToken(&creds[i]) != "" {
				chosen = &creds[i]
				break
			}
		}
	}
	if chosen == nil {
		return "", "", fmt.Errorf("nenhuma credencial do OpenCode encontrada (faça login com `opencode auth login`)")
	}
	return credentialToken(chosen), chosen.Value.Metadata.OrgID, nil
}

func (c *Client) fetchGoUsage(token, orgID string) (*UsageResponse, error) {
	endpoint := c.UsageEndpoint
	if endpoint == "" {
		endpoint = defaultGoUsageEndpoint
	}
	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if orgID != "" {
		req.Header.Set("x-opencode-org-id", orgID)
	}
	client := c.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, fmt.Errorf("credencial expirada ou inválida (abra o opencode para renovar o login)")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, truncate(strings.TrimSpace(string(body)), 200))
	}
	var out UsageResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("resposta inválida: %v", err)
	}
	return &out, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
