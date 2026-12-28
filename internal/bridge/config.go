package bridge

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Config preserves the JSON configuration format used by bridge.mjs.
type Config struct {
	Token        string     `json:"token"`
	AllowedUsers StringList `json:"allowedUsers"`
	OpenCodeBin  string     `json:"opencodeBin"`
	Cwd          string     `json:"cwd"`
	Model        string     `json:"model"`
	Agent        string     `json:"agent"`
	StatePath    string     `json:"statePath"`
	LogPath      string     `json:"logPath"`
	MaxChars     int        `json:"maxChars"`
}

// StringList accepts Telegram user IDs encoded as JSON numbers or strings.
type StringList []string

func (s *StringList) UnmarshalJSON(data []byte) error {
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		var str string
		if err := json.Unmarshal(item, &str); err == nil {
			out = append(out, str)
			continue
		}
		var num json.Number
		if err := json.Unmarshal(item, &num); err == nil {
			out = append(out, num.String())
		}
	}
	*s = out
	return nil
}

// DefaultConfigPath returns the standard per-user configuration location.
func DefaultConfigPath() string {
	return filepath.Join(os.Getenv("HOME"), ".config", "opencode-telegram", "config.json")
}

// LoadConfig reads path, or OPENCODE_TELEGRAM_CONFIG when path is empty, and
// applies the same defaults as the original single-package implementation.
func LoadConfig(path string) (Config, error) {
	if path == "" {
		path = os.Getenv("OPENCODE_TELEGRAM_CONFIG")
	}
	if path == "" {
		path = DefaultConfigPath()
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("config not found: %s", path)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("config parse failed: %v", err)
	}
	home := os.Getenv("HOME")
	if cfg.OpenCodeBin == "" {
		cfg.OpenCodeBin = filepath.Join(home, ".opencode", "bin", "opencode")
	}
	if cfg.Cwd == "" {
		cfg.Cwd = home
	}
	if cfg.StatePath == "" {
		cfg.StatePath = filepath.Join(home, ".local", "share", "opencode-telegram", "state.json")
	}
	if cfg.LogPath == "" {
		cfg.LogPath = filepath.Join(home, ".local", "share", "opencode-telegram", "bridge.log")
	}
	if cfg.MaxChars == 0 {
		cfg.MaxChars = 3900
	}
	return cfg, nil
}
