package junk

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jvs/field-kit/internal/config"
	"github.com/jvs/field-kit/internal/gitutil"
	"github.com/jvs/field-kit/internal/tmux"
)

const windowName = "kit-junk"

func Open(cfg config.Config, args []string) error {
	dataDir, err := config.DataDirPath(cfg.DataDir)
	if err != nil {
		return err
	}
	junkDir := filepath.Join(dataDir, "junk")

	topic := argValue(args, "--topic")
	item := argValue(args, "--item")

	switch {
	case topic != "" || item != "":
		return openFile(cfg, dataDir, junkDir, topic, item)
	case contains(args, "--new"):
		return openNewInteractive(cfg, dataDir, junkDir)
	default:
		return browse(cfg, dataDir, junkDir)
	}
}

func Toggle(cfg config.Config) error {
	if tmux.CurrentSession() == cfg.PopupSession {
		cur := tmux.CurrentWindow()
		tmux.DetachClient()
		if cur == windowName {
			return nil // same tool — just close
		}
		// Different kit window was showing — reopen junk after closing.
	}
	return Open(cfg, nil)
}

func browse(cfg config.Config, dataDir, junkDir string) error {
	if os.Getenv("TMUX") == "" {
		cmd := fmt.Sprintf("cd '%s' && %s .", junkDir, cfg.Editor)
		return tmux.RunDirect(cmd)
	}

	if err := tmux.EnsureSession(cfg.PopupSession); err != nil {
		return err
	}

	// Always start fresh so the tree reflects the current directory state.
	tmux.GracefulCloseWindow(cfg.PopupSession, windowName, cfg.Editor, cfg.CleanupKeys)
	cmd := fmt.Sprintf("cd '%s' && %s .; tmux detach-client", junkDir, cfg.Editor)
	if err := tmux.NewDetachedWindow(cfg.PopupSession, windowName, junkDir, cmd); err != nil {
		return err
	}

	if err := tmux.ShowSessionPopup(cfg.PopupSession, windowName); err != nil {
		return err
	}
	return gitutil.MaybeCommit(dataDir, "auto: junk", false, cfg.CommitInterval)
}

// openNewInteractive prompts for topic and item via stdin, then opens the file.
func openNewInteractive(cfg config.Config, dataDir, junkDir string) error {
	reader := bufio.NewReader(os.Stdin)

	fmt.Print("topic [scratch]: ")
	topic, err := reader.ReadString('\n')
	if err != nil {
		return fmt.Errorf("reading topic: %w", err)
	}

	fmt.Print("item [item]: ")
	item, err := reader.ReadString('\n')
	if err != nil {
		return fmt.Errorf("reading item: %w", err)
	}

	return openFile(cfg, dataDir, junkDir, strings.TrimSpace(topic), strings.TrimSpace(item))
}

// openFile creates the file at junk/<topic>/<item> and opens it in a popup.
func openFile(cfg config.Config, dataDir, junkDir, topic, item string) error {
	if topic == "" {
		topic = "scratch"
	}
	if item == "" {
		item = "item"
	}

	target := uniquePath(filepath.Join(junkDir, topic, item))

	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return fmt.Errorf("creating directory: %w", err)
	}
	if err := os.WriteFile(target, []byte{}, 0644); err != nil {
		return fmt.Errorf("creating file: %w", err)
	}

	cmd := fmt.Sprintf("cd '%s' && %s +startinsert '%s'", junkDir, cfg.Editor, target)
	if err := tmux.OpenPopup(cmd); err != nil {
		return err
	}
	return gitutil.MaybeCommit(dataDir, "auto: junk", false, cfg.CommitInterval)
}

// uniquePath returns path if it doesn't already exist, otherwise appends -2, -3, etc.
func uniquePath(path string) string {
	if _, err := os.Stat(path); err != nil {
		return path
	}
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s-%d%s", base, i, ext)
		if _, err := os.Stat(candidate); err != nil {
			return candidate
		}
	}
}

func argValue(args []string, key string) string {
	prefix := key + "="
	for _, a := range args {
		if strings.HasPrefix(a, prefix) {
			return strings.TrimPrefix(a, prefix)
		}
	}
	return ""
}

func contains(slice []string, s string) bool {
	for _, v := range slice {
		if v == s {
			return true
		}
	}
	return false
}
