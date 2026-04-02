package config

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/BurntSushi/toml"
)

type Config struct {
	DataDir          string `toml:"data_dir"`
	Editor           string `toml:"editor"`
	Timezone         string `toml:"timezone"`
	NotesFlushTime   string `toml:"notes_flush_time"`
	TodoFlushTimeout int    `toml:"todo_flush_timeout"`
	CommitInterval   int    `toml:"commit_interval"`
	PopupSession     string `toml:"popup_session"`
	CleanupKeys      string `toml:"cleanup_keys"`
}

func Defaults() Config {
	tz := time.Local.String()
	if tz == "Local" {
		tz = "UTC"
	}
	return Config{
		DataDir:          "~/kit",
		Editor:           "nvim",
		Timezone:         tz,
		NotesFlushTime:   "04:00",
		TodoFlushTimeout: 120,
		CommitInterval:   60,
		PopupSession:     "__kit__",
	}
}

// Load reads .kitrc from the data directory. If dataDir is empty, ~/kit is used.
// A missing file is not an error — Defaults() is returned instead.
func Load(dataDir string) (Config, error) {
	cfg := Defaults()
	if dataDir == "" {
		dataDir = cfg.DataDir
	}
	expanded, err := DataDirPath(dataDir)
	if err != nil {
		return cfg, err
	}
	path := filepath.Join(expanded, ".kitrc")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return cfg, nil
	}
	if err != nil {
		return cfg, fmt.Errorf("reading .kitrc: %w", err)
	}
	if _, err := toml.Decode(string(data), &cfg); err != nil {
		return cfg, fmt.Errorf("parsing .kitrc: %w", err)
	}
	return cfg, nil
}

// Save writes cfg to <DataDir>/.kitrc as TOML, creating the directory if needed.
func Save(cfg Config) error {
	expanded, err := DataDirPath(cfg.DataDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(expanded, 0755); err != nil {
		return fmt.Errorf("creating data dir: %w", err)
	}
	var buf bytes.Buffer
	buf.WriteString("# Field Kit configuration\n")
	buf.WriteString("# See: kit --help\n\n")
	if err := toml.NewEncoder(&buf).Encode(cfg); err != nil {
		return fmt.Errorf("encoding config: %w", err)
	}
	path := filepath.Join(expanded, ".kitrc")
	return os.WriteFile(path, buf.Bytes(), 0644)
}

// DataDirPath expands ~ and returns an absolute path.
func DataDirPath(raw string) (string, error) {
	if raw == "" {
		raw = "~/kit"
	}
	if len(raw) >= 2 && raw[:2] == "~/" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolving home dir: %w", err)
		}
		return filepath.Join(home, raw[2:]), nil
	}
	return filepath.Abs(raw)
}
