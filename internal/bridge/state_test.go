package bridge

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStorePersistAndSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private", "state.json")
	store := NewStore(path)
	if err := store.Mutate("chat-1", func(state *ChatState) {
		state.Model = "provider/model"
		state.Cwd = "/work"
		state.SessionID = "session-1"
	}); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("state permissions = %o, want 600", info.Mode().Perm())
	}

	loaded := NewStore(path)
	if err := loaded.Load(); err != nil {
		t.Fatal(err)
	}
	snapshot := loaded.Snapshot("chat-1")
	if snapshot.Model != "provider/model" || snapshot.Cwd != "/work" || snapshot.SessionID != "session-1" {
		t.Fatalf("unexpected snapshot: %+v", snapshot)
	}
	if snapshot.UpdatedAt == 0 {
		t.Error("UpdatedAt was not initialized")
	}

	snapshot.Model = "changed-outside-store"
	if got := loaded.Snapshot("chat-1").Model; got != "provider/model" {
		t.Errorf("snapshot aliases store state: %q", got)
	}
	if got := loaded.Snapshot("missing"); got.SessionID != "" || got.UpdatedAt != 0 {
		t.Errorf("missing chat = %+v, want zero value", got)
	}
}
