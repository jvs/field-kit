package todo

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jvs/field-kit/internal/config"
	"github.com/jvs/field-kit/internal/flush"
	"github.com/jvs/field-kit/internal/gitutil"
	"github.com/jvs/field-kit/internal/tmux"
)

const (
	stageWindowName = "kit-todo-stage"
	listWindowName  = "kit-todo-list"
)

func Open(cfg config.Config, args []string) error {
	dataDir, err := config.DataDirPath(cfg.DataDir)
	if err != nil {
		return err
	}

	target, err := resolveTarget(cfg, dataDir, args)
	if err != nil {
		return err
	}

	insertMode := contains(args, "--insert")

	if os.Getenv("TMUX") == "" {
		todoDir := filepath.Join(dataDir, "todo")
		nvimCmd := fmt.Sprintf("%s '%s'", cfg.Editor, target)
		if insertMode {
			nvimCmd = fmt.Sprintf("%s +startinsert '%s'", cfg.Editor, target)
		}
		return tmux.RunDirect(fmt.Sprintf("cd '%s' && %s", todoDir, nvimCmd))
	}

	return showWindow(cfg, dataDir, target, insertMode)
}

func Toggle(cfg config.Config) error {
	if tmux.CurrentSession() == cfg.PopupSession {
		cur := tmux.CurrentWindow()
		tmux.GracefulCloseWindow(cfg.PopupSession, stageWindowName, cfg.Editor, cfg.CleanupKeys)
		tmux.GracefulCloseWindow(cfg.PopupSession, listWindowName, cfg.Editor, cfg.CleanupKeys)
		if cur == stageWindowName || cur == listWindowName {
			return nil // same tool — just close
		}
		// Different kit window was showing — reopen todo after closing.
	}
	return Open(cfg, nil)
}

// FlushAndReopen is used by the alt+G keybinding. It checks what's currently
// open before flushing, then reopens the appropriate file:
//   - stage was open → flush → open list (show the result)
//   - otherwise      → flush → open fresh stage in insert mode
func FlushAndReopen(cfg config.Config) error {
	dataDir, err := config.DataDirPath(cfg.DataDir)
	if err != nil {
		return err
	}

	inTmux := os.Getenv("TMUX") != ""
	stageWasOpen := inTmux && tmux.WindowExists(cfg.PopupSession, stageWindowName)
	listWasOpen := inTmux && tmux.WindowExists(cfg.PopupSession, listWindowName)

	if inTmux {
		tmux.GracefulCloseWindow(cfg.PopupSession, stageWindowName, cfg.Editor, cfg.CleanupKeys)
		tmux.GracefulCloseWindow(cfg.PopupSession, listWindowName, cfg.Editor, cfg.CleanupKeys)
	}

	stagePath := filepath.Join(dataDir, "todo", "stage.md")
	listPath := filepath.Join(dataDir, "todo", "list.md")
	if err := doFlush(dataDir, stagePath, listPath, cfg.CommitInterval); err != nil {
		return err
	}

	if stageWasOpen {
		return Open(cfg, []string{"--list"})
	}
	if listWasOpen {
		return Open(cfg, []string{"--stage", "--insert"})
	}
	return Open(cfg, []string{"--stage", "--insert"})
}

func Flush(cfg config.Config) error {
	dataDir, err := config.DataDirPath(cfg.DataDir)
	if err != nil {
		return err
	}
	// Close any open popup window before reading files.
	if os.Getenv("TMUX") != "" {
		tmux.GracefulCloseWindow(cfg.PopupSession, stageWindowName, cfg.Editor, cfg.CleanupKeys)
		tmux.GracefulCloseWindow(cfg.PopupSession, listWindowName, cfg.Editor, cfg.CleanupKeys)
	}
	stagePath := filepath.Join(dataDir, "todo", "stage.md")
	listPath := filepath.Join(dataDir, "todo", "list.md")
	return doFlush(dataDir, stagePath, listPath, cfg.CommitInterval)
}

// resolveTarget determines which file to open, running auto-flush if needed.
func resolveTarget(cfg config.Config, dataDir string, args []string) (string, error) {
	stagePath := filepath.Join(dataDir, "todo", "stage.md")
	listPath := filepath.Join(dataDir, "todo", "list.md")

	forceStage := contains(args, "--stage")
	forceList := contains(args, "--list")

	if !forceStage && !forceList {
		timeout := time.Duration(cfg.TodoFlushTimeout) * time.Minute
		old, err := flush.FileOlderThan(stagePath, timeout)
		if err == nil && old {
			stageData, err := os.ReadFile(stagePath)
			if err == nil && len(strings.TrimSpace(string(stageData))) > 0 {
				if err := doFlush(dataDir, stagePath, listPath, cfg.CommitInterval); err != nil {
					return "", fmt.Errorf("auto-flush: %w", err)
				}
				forceList = true
			}
		}
	}

	switch {
	case forceStage:
		return stagePath, nil
	case forceList:
		return listPath, nil
	default:
		info, err := os.Stat(stagePath)
		if err == nil && info.Size() > 0 {
			return stagePath, nil
		}
		return listPath, nil
	}
}

// showWindow creates a fresh kit-todo window in the popup session with nvim
// open on target, then displays it as a popup overlay.
// Always recreates the window so the correct file is opened based on current state.
func showWindow(cfg config.Config, dataDir, target string, insertMode bool) error {
	todoDir := filepath.Join(dataDir, "todo")
	stagePath := filepath.Join(dataDir, "todo", "stage.md")

	winName := listWindowName
	if target == stagePath {
		winName = stageWindowName
	}

	if err := tmux.EnsureSession(cfg.PopupSession); err != nil {
		return err
	}

	// Always kill both windows so we open the right file cleanly.
	tmux.GracefulCloseWindow(cfg.PopupSession, stageWindowName, cfg.Editor, cfg.CleanupKeys)
	tmux.GracefulCloseWindow(cfg.PopupSession, listWindowName, cfg.Editor, cfg.CleanupKeys)

	nvimCmd := fmt.Sprintf("%s '%s'", cfg.Editor, target)
	if insertMode {
		nvimCmd = fmt.Sprintf("%s +startinsert '%s'", cfg.Editor, target)
	}
	cmd := fmt.Sprintf("cd '%s' && %s; tmux detach-client", todoDir, nvimCmd)
	if err := tmux.NewDetachedWindow(cfg.PopupSession, winName, todoDir, cmd); err != nil {
		return err
	}

	if err := tmux.ShowSessionPopup(cfg.PopupSession, winName); err != nil {
		return err
	}

	return gitutil.MaybeCommit(dataDir, "auto: todo", false, cfg.CommitInterval)
}

func doFlush(dataDir, stagePath, listPath string, commitInterval int) error {
	stageData, err := os.ReadFile(stagePath)
	if err != nil {
		return fmt.Errorf("reading stage.md: %w", err)
	}
	if len(strings.TrimSpace(string(stageData))) == 0 {
		return nil
	}

	listData, err := os.ReadFile(listPath)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("reading list.md: %w", err)
	}

	combined := stageData
	if len(listData) > 0 {
		if !strings.HasSuffix(string(stageData), "\n") {
			combined = append(combined, '\n')
		}
		combined = append(combined, '\n') // blank line between stage and list
		combined = append(combined, listData...)
	}

	if err := os.WriteFile(listPath, combined, 0644); err != nil {
		return fmt.Errorf("writing list.md: %w", err)
	}
	if err := os.WriteFile(stagePath, []byte{}, 0644); err != nil {
		return fmt.Errorf("clearing stage.md: %w", err)
	}

	return gitutil.MaybeCommit(dataDir, "flush: todo", true, commitInterval)
}

func contains(slice []string, s string) bool {
	for _, v := range slice {
		if v == s {
			return true
		}
	}
	return false
}
