package telegram

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestGetMeAndUpdates(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/getMe":
			_, _ = w.Write([]byte(`{"ok":true,"result":{"id":10,"username":"test_bot"}}`))
		case "/getUpdates":
			var payload struct {
				Offset  int64 `json:"offset"`
				Timeout int64 `json:"timeout"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				t.Error(err)
			}
			if payload.Offset != 42 || payload.Timeout != 50 {
				t.Errorf("payload = %+v", payload)
			}
			_, _ = w.Write([]byte(`{"ok":true,"result":[{"update_id":42,"message":{"message_id":7,"chat":{"id":99},"text":"oi"}}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := NewClient(Options{APIBase: server.URL, HTTPClient: server.Client()})

	me, err := client.GetMe(context.Background(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if me.ID != 10 || me.Username != "test_bot" {
		t.Errorf("me = %+v", me)
	}
	updates, err := client.GetUpdates(context.Background(), 42, 50*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if len(updates) != 1 || updates[0].Message == nil || updates[0].Message.Text != "oi" || updates[0].Message.Chat.ID != 99 {
		t.Errorf("updates = %+v", updates)
	}
}

func TestSendMessageHTMLFallsBackToPlainText(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		if payload["parse_mode"] == "HTML" {
			_, _ = w.Write([]byte(`{"ok":false,"description":"bad entities"}`))
			return
		}
		if payload["text"] != "texto" {
			t.Errorf("fallback text = %q", payload["text"])
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":123}}`))
	}))
	defer server.Close()
	client := NewClient(Options{APIBase: server.URL, HTTPClient: server.Client()})

	id, ok := client.SendMessageHTML("chat", "<b>texto</b>")
	if !ok || id != 123 || calls != 2 {
		t.Errorf("id=%d ok=%v calls=%d", id, ok, calls)
	}
}
