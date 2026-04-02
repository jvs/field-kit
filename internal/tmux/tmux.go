package tmux

import (
	"fmt"
	"os"
	"os/exec"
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

// OpenPopup opens shellCmd in a tmux popup. If not inside tmux, runs it directly.
func OpenPopup(shellCmd string) error {
	if os.Getenv("TMUX") == "" {
		return runDirect(shellCmd)
	}
	c := exec.Command("tmux", "popup", "-E", "-w", "80%", "-h", "80%", shellCmd)
	return c.Run()
}

// OpenSession switches to or creates a named fullscreen tmux session running shellCmd.
// If the session already exists, switches to it without changing what's running.
// If not inside tmux, runs shellCmd directly.
func OpenSession(name, shellCmd string) error {
	if os.Getenv("TMUX") == "" {
		return runDirect(shellCmd)
	}
	check := exec.Command("tmux", "has-session", "-t", name)
	if check.Run() != nil {
		// Session doesn't exist — create it detached
		create := exec.Command("tmux", "new-session", "-d", "-s", name, shellCmd)
		if out, err := create.CombinedOutput(); err != nil {
			return fmt.Errorf("creating tmux session %q: %w\n%s", name, err, out)
		}
	}
	sw := exec.Command("tmux", "switch-client", "-t", name)
	if out, err := sw.CombinedOutput(); err != nil {
		return fmt.Errorf("switching to tmux session %q: %w\n%s", name, err, out)
	}
	return nil
}

// EditorCmd builds a shell command string to open path in editor.
func EditorCmd(editor, path string) string {
	return editor + " '" + path + "'"
}

// runDirect runs shellCmd via sh -c with stdio inherited from the parent process.
func runDirect(shellCmd string) error {
	c := exec.Command("sh", "-c", shellCmd)
	c.Stdin = os.Stdin
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	return c.Run()
}
