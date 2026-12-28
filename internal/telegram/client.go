// Package telegram implements Telegram transport and presentation concerns.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const defaultUploadDir = "/tmp/opencode/telegram-uploads"

// Options configures a Client without relying on application globals.
type Options struct {
	Token      string
	APIBase    string
	FileBase   string
	MaxChars   int
	UploadDir  string
	HTTPClient *http.Client
	Logf       func(string, ...any)
}

// Client is a Telegram Bot API client.
type Client struct {
	apiBase    string
	fileBase   string
	maxChars   int
	uploadDir  string
	httpClient *http.Client
	log        func(string, ...any)
}

func NewClient(opts Options) *Client {
	apiBase := strings.TrimRight(opts.APIBase, "/")
	if apiBase == "" {
		apiBase = "https://api.telegram.org/bot" + opts.Token
	}
	fileBase := strings.TrimRight(opts.FileBase, "/")
	if fileBase == "" {
		fileBase = "https://api.telegram.org/file/bot" + opts.Token
	}
	maxChars := opts.MaxChars
	if maxChars == 0 {
		maxChars = 3900
	}
	uploadDir := opts.UploadDir
	if uploadDir == "" {
		uploadDir = defaultUploadDir
	}
	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &Client{
		apiBase:    apiBase,
		fileBase:   fileBase,
		maxChars:   maxChars,
		uploadDir:  uploadDir,
		httpClient: httpClient,
		log:        opts.Logf,
	}
}

func (c *Client) logf(format string, args ...any) {
	if c.log != nil {
		c.log(format, args...)
	}
}

// Wire types used by polling and message handling.
type envelope struct {
	OK          bool            `json:"ok"`
	ErrorCode   int             `json:"error_code"`
	Description string          `json:"description"`
	Result      json.RawMessage `json:"result"`
}

type Update struct {
	UpdateID int64    `json:"update_id"`
	Message  *Message `json:"message"`
}

type Message struct {
	MessageID int64    `json:"message_id"`
	From      *User    `json:"from"`
	Chat      Chat     `json:"chat"`
	Text      string   `json:"text"`
	Caption   string   `json:"caption"`
	Photo     []Photo  `json:"photo"`
	Document  *FileRef `json:"document"`
	Audio     *FileRef `json:"audio"`
	Voice     *FileRef `json:"voice"`
}

type User struct {
	ID int64 `json:"id"`
}

type Chat struct {
	ID int64 `json:"id"`
}

type Photo struct {
	FileID string `json:"file_id"`
}

type FileRef struct {
	FileID string `json:"file_id"`
}

type Me struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

type resultMessage struct {
	MessageID int64 `json:"message_id"`
}

type resultFile struct {
	FilePath string `json:"file_path"`
}

func (c *Client) call(ctx context.Context, method string, payload any, timeout time.Duration) (*envelope, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	requestCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, c.apiBase+"/"+method, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var env envelope
	if err := json.Unmarshal(responseBody, &env); err != nil {
		return nil, fmt.Errorf("resposta inválida de %s: %v", method, err)
	}
	if !env.OK {
		c.logf("tg %s error: %s", method, truncate(string(responseBody), 300))
	}
	return &env, nil
}

func apiError(method string, env *envelope) error {
	if env == nil {
		return fmt.Errorf("%s falhou", method)
	}
	detail := env.Description
	if detail == "" {
		detail = string(env.Result)
	}
	return fmt.Errorf("%s falhou: %s", method, truncate(detail, 200))
}

// GetMe waits for a valid bot identity from Telegram.
func (c *Client) GetMe(ctx context.Context, timeout time.Duration) (Me, error) {
	env, err := c.call(ctx, "getMe", map[string]any{}, timeout)
	if err != nil {
		return Me{}, err
	}
	if env == nil || !env.OK {
		return Me{}, apiError("getMe", env)
	}
	var me Me
	if err := json.Unmarshal(env.Result, &me); err != nil {
		return Me{}, fmt.Errorf("getMe inválido: %v", err)
	}
	return me, nil
}

// GetUpdates performs one long-polling request for message updates.
func (c *Client) GetUpdates(ctx context.Context, offset int64, timeout time.Duration) ([]Update, error) {
	payload := map[string]any{
		"offset":          offset,
		"timeout":         int64(timeout / time.Second),
		"allowed_updates": []string{"message"},
	}
	env, err := c.call(ctx, "getUpdates", payload, timeout+30*time.Second)
	if err != nil {
		return nil, err
	}
	if env == nil || !env.OK {
		return nil, apiError("getUpdates", env)
	}
	var updates []Update
	if err := json.Unmarshal(env.Result, &updates); err != nil {
		return nil, fmt.Errorf("getUpdates inválido: %v", err)
	}
	return updates, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
