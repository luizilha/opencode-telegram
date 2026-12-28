package bridge

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// ChatState is the persisted per-chat OpenCode configuration.
type ChatState struct {
	SessionID  string `json:"sessionID,omitempty"`
	SessionCwd string `json:"sessionCwd,omitempty"`
	Model      string `json:"model,omitempty"`
	Cwd        string `json:"cwd,omitempty"`
	Agent      string `json:"agent,omitempty"`
	UpdatedAt  int64  `json:"updatedAt"`
}

type State struct {
	Chats map[string]*ChatState `json:"chats"`
}

// Store serializes state access and persists changes as private JSON files.
type Store struct {
	mu    sync.Mutex
	path  string
	state State
}

func NewStore(path string) *Store {
	return &Store{path: path, state: State{Chats: map[string]*ChatState{}}}
}

// Load restores state when the file exists and is readable. Startup remains
// non-fatal when it is unavailable, matching the previous behavior.
func (s *Store) Load() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := json.Unmarshal(data, &s.state); err != nil {
		return err
	}
	if s.state.Chats == nil {
		s.state.Chats = map[string]*ChatState{}
	}
	return nil
}

// Snapshot returns a copy that is safe for concurrent reads.
func (s *Store) Snapshot(chatID string) ChatState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if chat, ok := s.state.Chats[chatID]; ok {
		return *chat
	}
	return ChatState{}
}

// Mutate applies fn while holding the store lock and persists the new state.
func (s *Store) Mutate(chatID string, fn func(*ChatState)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	chat, ok := s.state.Chats[chatID]
	if !ok {
		chat = &ChatState{UpdatedAt: time.Now().UnixMilli()}
		s.state.Chats[chatID] = chat
	}
	fn(chat)
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	data, err := json.MarshalIndent(&s.state, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(s.path, data, 0o600); err != nil {
		return err
	}
	return nil
}
