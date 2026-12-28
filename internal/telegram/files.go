package telegram

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func mimeFor(file string) string {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(file)), ".")
	switch ext {
	case "png":
		return "image/png"
	case "jpg", "jpeg":
		return "image/jpeg"
	case "gif":
		return "image/gif"
	case "webp":
		return "image/webp"
	case "bmp":
		return "image/bmp"
	case "pdf":
		return "application/pdf"
	case "txt":
		return "text/plain"
	case "csv":
		return "text/csv"
	case "json":
		return "application/json"
	case "zip":
		return "application/zip"
	case "log":
		return "text/plain"
	case "md":
		return "text/markdown"
	default:
		return "application/octet-stream"
	}
}

func (c *Client) SendFile(chatID, filePath string, asDocument bool, caption string) bool {
	data, err := os.ReadFile(filePath)
	if err != nil {
		c.logf("sendFile read: %v", err)
		return false
	}
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	_ = writer.WriteField("chat_id", chatID)
	if caption != "" {
		_ = writer.WriteField("caption", truncateRunes(caption, 1000))
	}
	method := "sendPhoto"
	fieldName := "photo"
	if asDocument {
		method = "sendDocument"
		fieldName = "document"
	}
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, fieldName, filepath.Base(filePath)))
	header.Set("Content-Type", mimeFor(filePath))
	part, err := writer.CreatePart(header)
	if err != nil {
		return false
	}
	_, _ = part.Write(data)
	_ = writer.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.apiBase+"/"+method, &buf)
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := c.httpClient.Do(req)
	if err != nil {
		c.logf("%s erro: %v", method, err)
		return false
	}
	defer resp.Body.Close()
	responseBody, _ := io.ReadAll(resp.Body)
	var env envelope
	if json.Unmarshal(responseBody, &env) == nil && !env.OK {
		c.logf("%s falhou: %s", method, truncate(string(responseBody), 200))
		return false
	}
	return true
}

// DiffFile is the Telegram-facing representation of an OpenCode diff.
type DiffFile struct {
	File      string
	Path      string
	Patch     string
	Additions *int
	Deletions *int
}

func (c *Client) SendDiff(chatID string, file DiffFile) {
	path := file.File
	if path == "" {
		path = file.Path
	}
	if path == "" {
		path = "arquivo"
	}
	patch := file.Patch
	if patch == "" {
		return
	}
	stats := ""
	if file.Additions != nil || file.Deletions != nil {
		add, del := 0, 0
		if file.Additions != nil {
			add = *file.Additions
		}
		if file.Deletions != nil {
			del = *file.Deletions
		}
		stats = fmt.Sprintf(" <i>(+%d −%d)</i>", add, del)
	}
	header := "📝 <b>" + escapeHTML(path) + "</b>" + stats

	if len(patch) <= 3500 {
		_, _ = c.call(context.Background(), "sendMessage", map[string]any{
			"chat_id":                  chatID,
			"text":                     header + "\n<pre>" + escapeHTML(patch) + "</pre>",
			"parse_mode":               "HTML",
			"disable_web_page_preview": true,
		}, 60*time.Second)
		return
	}

	_, _ = c.call(context.Background(), "sendMessage", map[string]any{
		"chat_id":                  chatID,
		"text":                     header + "\n<i>diff grande — enviado como arquivo</i>",
		"parse_mode":               "HTML",
		"disable_web_page_preview": true,
	}, 60*time.Second)

	tmp := filepath.Join(c.uploadDir, fmt.Sprintf("diff-%d-%s.diff", time.Now().UnixMilli(), randHex(4)))
	_ = os.MkdirAll(c.uploadDir, 0o700)
	_ = os.WriteFile(tmp, []byte(patch), 0o600)
	c.SendFile(chatID, tmp, true, path)
	_ = os.Remove(tmp)
}

func randHex(n int) string {
	b := make([]byte, (n+1)/2)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)[:n]
}

// DownloadFile downloads a Telegram file into the private upload directory.
func (c *Client) DownloadFile(fileID string) (string, error) {
	env, err := c.call(context.Background(), "getFile", map[string]any{"file_id": fileID}, 60*time.Second)
	if err != nil {
		return "", err
	}
	if env == nil || !env.OK {
		return "", fmt.Errorf("getFile falhou")
	}
	var result resultFile
	if err := json.Unmarshal(env.Result, &result); err != nil || result.FilePath == "" {
		return "", fmt.Errorf("getFile sem file_path")
	}
	url := c.fileBase + "/" + result.FilePath
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	_ = os.MkdirAll(c.uploadDir, 0o700)
	_ = os.Chmod(c.uploadDir, 0o700)
	ext := ""
	if i := strings.LastIndex(result.FilePath, "."); i >= 0 {
		ext = result.FilePath[i:]
	}
	name := fmt.Sprintf("%d-%s%s", time.Now().UnixMilli(), randHex(8), ext)
	dest := filepath.Join(c.uploadDir, name)
	if err := os.WriteFile(dest, body, 0o600); err != nil {
		return "", err
	}
	return dest, nil
}
