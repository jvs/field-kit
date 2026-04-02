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
		// Called from the tmux command-prompt keybinding with explicit values.
		return openFile(cfg, dataDir, junkDir, topic, item)
	case contains(args, "--new"):
		// CLI fallback: prompt via stdin.
		return openNewInteractive(cfg, dataDir, junkDir)
	default:
		// Browse mode: open junk directory in nvim.
		cmd := fmt.Sprintf("cd '%s' && %s '%s'", junkDir, cfg.Editor, junkDir)
		if err := tmux.OpenPopup(cmd); err != nil {
			return err
		}
		return gitutil.MaybeCommit(dataDir, "auto: junk", false, cfg.CommitInterval)
	}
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

// openFile creates the file at junk/<topic>/<item> and opens it in the editor.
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
// Any stat error (including "not a directory") is treated as "not exists".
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

// argValue extracts the value from a "--key=value" arg.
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
