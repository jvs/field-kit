package tmux

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// KeybindingsContent returns the tmux keybinding config as a string.
func KeybindingsContent() string {
	return `bind -n M-g run-shell "kit toggle todo"
bind -n M-G run-shell "kit flush-reopen todo"
bind -n M-f if-shell "[ '#{session_name}' = 'field notes' ]" "switch-client -l" "run-shell 'kit open notes' \; switch-client -t 'field notes'"
bind -n M-F run-shell "kit open notes --new" \; switch-client -t "field notes"
bind -n M-d run-shell "kit toggle junk"
bind -n M-D command-prompt -p "topic:,item:" "run-shell 'kit open junk --topic=%1 --item=%2'"
bind -n M-s run-shell "kit open calc"
bind -n M-S run-shell "kit flush calc && kit open calc"
`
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
	return os.WriteFile(path, []byte(KeybindingsContent()), 0644)
}

// SourceFileLine returns the line to add to ~/.tmux.conf.
func SourceFileLine(keybindingsPath string) string {
	return fmt.Sprintf(`if-shell "[ -f %s ]" "source-file %s"`, keybindingsPath, keybindingsPath)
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
	content += "\n# Field Kit keybindings\n" + line + "\n"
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
		if strings.Contains(l, keybindingsPath) {
			// Remove the preceding comment and any blank line before it.
			if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "# Field Kit keybindings" {
				out = out[:len(out)-1]
			}
			if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
				out = out[:len(out)-1]
			}
			continue
		}
		out = append(out, l)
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

// SessionExists returns true if a tmux session with the given name exists.
func SessionExists(name string) bool {
	return exec.Command("tmux", "has-session", "-t", name).Run() == nil
}

// EnsureSession creates a detached tmux session if it doesn't already exist.
func EnsureSession(name string) error {
	if SessionExists(name) {
		return nil
	}
	out, err := exec.Command("tmux", "new-session", "-d", "-s", name).CombinedOutput()
	if err != nil {
		return fmt.Errorf("creating session %q: %w\n%s", name, err, out)
	}
	return nil
}

// NewSessionWithWindow creates a detached session with a single named window
// running shellCmd. No default shell window is created.
func NewSessionWithWindow(session, window, cwd, shellCmd string) error {
	out, err := exec.Command("tmux", "new-session", "-d", "-s", session, "-n", window, "-c", cwd, shellCmd).CombinedOutput()
	if err != nil {
		return fmt.Errorf("creating session %q: %w\n%s", session, err, out)
	}
	return nil
}

// WindowExists returns true if the named window exists in the session.
func WindowExists(session, window string) bool {
	out, err := exec.Command("tmux", "list-windows", "-t", session, "-F", "#{window_name}").Output()
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.TrimSpace(line) == window {
			return true
		}
	}
	return false
}

// NewDetachedWindow creates a new detached window in session running shellCmd with cwd.
func NewDetachedWindow(session, window, cwd, shellCmd string) error {
	out, err := exec.Command("tmux", "new-window", "-d", "-t", session, "-n", window, "-c", cwd, shellCmd).CombinedOutput()
	if err != nil {
		return fmt.Errorf("creating window %q in %q: %w\n%s", window, session, err, out)
	}
	return nil
}

// ShowSessionPopup displays session:window as a popup overlay via display-popup.
// Returns after the user detaches from the popup.
func ShowSessionPopup(session, window string) error {
	target := session + ":" + window
	out, err := exec.Command("tmux", "display-popup", "-h", "80%", "-w", "80%", "-EE",
		"tmux attach-session -t '"+target+"'").CombinedOutput()
	if err != nil {
		return fmt.Errorf("showing popup %q: %w\n%s", target, err, out)
	}
	return nil
}

// CurrentSession returns the name of the current tmux session.
func CurrentSession() string {
	out, err := exec.Command("tmux", "display-message", "-p", "#{session_name}").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// CurrentWindow returns the name of the current tmux window.
func CurrentWindow() string {
	out, err := exec.Command("tmux", "display-message", "-p", "#{window_name}").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// DetachClient detaches the current tmux client, closing any popup overlay.
func DetachClient() error {
	return exec.Command("tmux", "detach-client").Run()
}

// SwitchClient switches the current tmux client to the named session.
func SwitchClient(session string) error {
	out, err := exec.Command("tmux", "switch-client", "-t", session).CombinedOutput()
	if err != nil {
		return fmt.Errorf("switching to session %q: %w\n%s", session, err, out)
	}
	return nil
}

// SelectWindow switches to a named window within a session.
// Use this when already inside the session to avoid nested popups.
func SelectWindow(session, window string) error {
	out, err := exec.Command("tmux", "select-window", "-t", session+":"+window).CombinedOutput()
	if err != nil {
		return fmt.Errorf("selecting window %q in %q: %w\n%s", window, session, err, out)
	}
	return nil
}

// KillWindow kills the named window without detaching clients from the session.
// Use this for non-popup sessions where detaching would kick the user out.
func KillWindow(session, window string) {
	exec.Command("tmux", "kill-window", "-t", session+":"+window).Run()
}

// ForceCloseWindow detaches all clients from session and kills the named window.
// Used before flushing to ensure no editor has the file open, and to close
// any popup overlay showing the window.
func ForceCloseWindow(session, window string) {
	exec.Command("tmux", "detach-client", "-s", session).Run()
	exec.Command("tmux", "kill-window", "-t", session+":"+window).Run()
}

// PaneCurrentCommand returns the name of the foreground process running in the
// named window (e.g. "nvim"), or "" on error.
func PaneCurrentCommand(session, window string) string {
	out, err := exec.Command("tmux", "display-message", "-t", session+":"+window,
		"-p", "#{pane_current_command}").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// GracefulCloseWindow sends cleanupKeys to the window first if the editor is
// currently the foreground process, then force-closes it. If cleanupKeys is
// empty the behaviour is identical to ForceCloseWindow.
func GracefulCloseWindow(session, window, editor, cleanupKeys string) {
	if cleanupKeys != "" && editor != "" {
		editorBin := filepath.Base(strings.Fields(editor)[0])
		if PaneCurrentCommand(session, window) == editorBin {
			SendKeys(session, window, cleanupKeys)
			time.Sleep(200 * time.Millisecond)
		}
	}
	ForceCloseWindow(session, window)
}

// SendKeys sends a key sequence to a tmux window.
func SendKeys(session, window, keys string) error {
	out, err := exec.Command("tmux", "send-keys", "-t", session+":"+window, keys, "").CombinedOutput()
	if err != nil {
		return fmt.Errorf("send-keys to %s:%s: %w\n%s", session, window, err, out)
	}
	return nil
}

// EditorCmd builds a shell command string to open path in editor.
func EditorCmd(editor, path string) string {
	return editor + " '" + path + "'"
}

// RunDirect runs shellCmd via sh -c with stdio inherited from the parent process.
// Use this when already inside a popup or session and no further wrapping is needed.
func RunDirect(shellCmd string) error {
	return runDirect(shellCmd)
}

// runDirect is the unexported implementation.
func runDirect(shellCmd string) error {
	c := exec.Command("sh", "-c", shellCmd)
	c.Stdin = os.Stdin
	c.Stdout = os.Stdout
	c.Stderr = os.Stderr
	return c.Run()
}
