package tmux

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const keybindings = `bind -n M-g run-shell "kit open todo"
bind -n M-G run-shell "kit flush todo && kit open todo --list"
bind -n M-f run-shell "kit open notes"
bind -n M-F run-shell "kit open notes --new"
bind -n M-d run-shell "kit open junk"
bind -n M-D run-shell "kit open junk --new"
bind -n M-s run-shell "kit open calc"
bind -n M-S run-shell "kit flush calc && kit open calc"
`

// KeybindingsContent returns the tmux keybinding config as a string.
func KeybindingsContent() string {
	return keybindings
}

// KeybindingsFilePath returns ~/.config/kit/keybindings.tmux.
func KeybindingsFilePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolving home dir: %w", err)
	}
	return filepath.Join(home, ".config", "kit", "keybindings.tmux"), nil
}

// WriteKeybindingsFile writes the keybinding config to path, creating parent dirs as needed.
func WriteKeybindingsFile(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("creating keybindings dir: %w", err)
	}
	return os.WriteFile(path, []byte(keybindings), 0644)
}

// SourceFileLine returns the line to add to ~/.tmux.conf.
func SourceFileLine(keybindingsPath string) string {
	return fmt.Sprintf("source-file %s", keybindingsPath)
}

// TmuxConfPath returns ~/.tmux.conf.
func TmuxConfPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolving home dir: %w", err)
	}
	return filepath.Join(home, ".tmux.conf"), nil
}

// AddSourceFileLine appends the source-file directive to ~/.tmux.conf if not already present.
// Returns true if the line was added.
func AddSourceFileLine(tmuxConfPath, keybindingsPath string) (bool, error) {
	line := SourceFileLine(keybindingsPath)
	data, err := os.ReadFile(tmuxConfPath)
	if err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("reading tmux.conf: %w", err)
	}
	content := string(data)
	for _, l := range strings.Split(content, "\n") {
		if strings.TrimSpace(l) == line {
			return false, nil
		}
	}
	if len(content) > 0 && !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	content += line + "\n"
	if err := os.WriteFile(tmuxConfPath, []byte(content), 0644); err != nil {
		return false, fmt.Errorf("writing tmux.conf: %w", err)
	}
	return true, nil
}

// RemoveSourceFileLine removes any line containing keybindingsPath from ~/.tmux.conf.
func RemoveSourceFileLine(tmuxConfPath, keybindingsPath string) error {
	data, err := os.ReadFile(tmuxConfPath)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading tmux.conf: %w", err)
	}
	lines := strings.Split(string(data), "\n")
	var out []string
	for _, l := range lines {
		if !strings.Contains(l, keybindingsPath) {
			out = append(out, l)
		}
	}
	result := strings.Join(out, "\n")
	// Ensure we don't leave a trailing blank line from the removal
	result = strings.TrimRight(result, "\n") + "\n"
	return os.WriteFile(tmuxConfPath, []byte(result), 0644)
}
