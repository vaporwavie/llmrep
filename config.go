package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// config is the small, user-writable state persisted between runs.
type config struct {
	Theme string `json:"theme"`
}

func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "llmrep", "config.json"), nil
}

func loadConfig() config {
	var c config
	p, err := configPath()
	if err != nil {
		return c
	}
	if data, err := os.ReadFile(p); err == nil {
		json.Unmarshal(data, &c)
	}
	return c
}

// saveConfig writes best-effort; a read-only home just means no persistence.
func saveConfig(c config) {
	p, err := configPath()
	if err != nil {
		return
	}
	if os.MkdirAll(filepath.Dir(p), 0o755) != nil {
		return
	}
	if data, err := json.MarshalIndent(c, "", "  "); err == nil {
		os.WriteFile(p, data, 0o644)
	}
}
