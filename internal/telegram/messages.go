package telegram

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

func chunk(text string, size int) []string {
	if text == "" {
		return []string{"…"}
	}
	var out []string
	rest := text
	for len(rest) > size {
		cut := strings.LastIndex(rest[:size], "\n")
		if cut < size/2 {
			cut = size
		}
		out = append(out, rest[:cut])
		rest = strings.TrimLeft(rest[cut:], "\n")
	}
	if len(rest) > 0 {
		out = append(out, rest)
	}
	return out
}

// SendMessage sends plain text, splitting it into Telegram-sized parts.
func (c *Client) SendMessage(chatID, text string, extra map[string]any) (int64, bool) {
	parts := chunk(text, c.maxChars)
	var first int64
	for i, part := range parts {
		payload := map[string]any{
			"chat_id":                  chatID,
			"text":                     part,
			"disable_web_page_preview": true,
		}
		if i == 0 {
			for key, value := range extra {
				payload[key] = value
			}
		}
		env, err := c.call(context.Background(), "sendMessage", payload, 60*time.Second)
		if err == nil && env.OK {
			var result resultMessage
			if json.Unmarshal(env.Result, &result) == nil && i == 0 {
				first = result.MessageID
			}
		}
	}
	return first, first != 0
}

func (c *Client) SendChatAction(chatID, action string) {
	_, _ = c.call(context.Background(), "sendChatAction", map[string]any{
		"chat_id": chatID,
		"action":  action,
	}, 30*time.Second)
}

// SendMessageHTML sends rendered Telegram HTML and falls back to plain text if
// Telegram rejects the entities.
func (c *Client) SendMessageHTML(chatID, html string) (int64, bool) {
	env, err := c.call(context.Background(), "sendMessage", map[string]any{
		"chat_id":                  chatID,
		"text":                     html,
		"parse_mode":               "HTML",
		"disable_web_page_preview": true,
	}, 60*time.Second)
	if err == nil && env.OK {
		var result resultMessage
		if json.Unmarshal(env.Result, &result) == nil && result.MessageID != 0 {
			return result.MessageID, true
		}
	}
	return c.SendMessage(chatID, stripHTML(html), nil)
}

// EditMessageText replaces a plain-text status message.
func (c *Client) EditMessageText(chatID string, messageID int64, text string) bool {
	env, err := c.call(context.Background(), "editMessageText", map[string]any{
		"chat_id":                  chatID,
		"message_id":               messageID,
		"text":                     text,
		"disable_web_page_preview": true,
	}, 60*time.Second)
	if err == nil && env.OK {
		return true
	}
	return env != nil && strings.Contains(env.Description, "message is not modified")
}

// EditMessageHTML edits rendered Telegram HTML and falls back to plain text if
// Telegram rejects the entities.
func (c *Client) EditMessageHTML(chatID string, messageID int64, html string) bool {
	env, err := c.call(context.Background(), "editMessageText", map[string]any{
		"chat_id":                  chatID,
		"message_id":               messageID,
		"text":                     html,
		"parse_mode":               "HTML",
		"disable_web_page_preview": true,
	}, 60*time.Second)
	if err == nil && env.OK {
		return true
	}
	if env != nil && strings.Contains(env.Description, "message is not modified") {
		return true
	}
	return c.EditMessageText(chatID, messageID, stripHTML(html))
}
