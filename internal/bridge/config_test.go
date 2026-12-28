package bridge

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadConfigDefaultsAndAllowedUsers(t *testing.T) {
	t.Setenv("HOME", "/home/test")
	path := filepath.Join(t.TempDir(), "config.json")
	data := []byte(`{"token":"test-token","allowedUsers":[123,"456"]}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.OpenCodeBin != "/home/test/.opencode/bin/opencode" {
		t.Errorf("OpenCodeBin = %q", cfg.OpenCodeBin)
	}
	if cfg.Cwd != "/home/test" || cfg.MaxChars != 3900 {
		t.Errorf("defaults not applied: %+v", cfg)
	}
	if cfg.StatePath != "/home/test/.local/share/opencode-telegram/state.json" {
		t.Errorf("StatePath = %q", cfg.StatePath)
	}
	if len(cfg.AllowedUsers) != 2 || cfg.AllowedUsers[0] != "123" || cfg.AllowedUsers[1] != "456" {
		t.Errorf("AllowedUsers = %#v", cfg.AllowedUsers)
	}
}
